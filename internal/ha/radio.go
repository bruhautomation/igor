package ha

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/go-esphome-device/api"
	"google.golang.org/protobuf/proto"

	"github.com/bruhautomation/openigor/internal/bt"
)

// Links are how many Bluetooth devices can be connected at once for Home Assistant.
const Links = 3

// RadioCan is what Home Assistant is told of the radio.
const RadioCan = esphome.BluetoothPassiveScan | esphome.BluetoothActiveConnections | esphome.BluetoothRemoteCaching | esphome.BluetoothPairing |
	esphome.BluetoothCacheClearing | esphome.BluetoothRawAdvertisements | esphome.BluetoothStateAndMode | esphome.BluetoothConnectionParams

// Proxy lends the device's Bluetooth to Home Assistant: it hears what sensors nearby say, and connects to
// those that want that.
type Proxy struct {
	// Want is told when Home Assistant wants to hear, and whether devices should be asked for more.
	Want func(hear, ask bool)

	mu    sync.Mutex
	radio *bt.Host
	conn  *esphome.Conn
	ask   bool
	bad   bool
	wait  []*api.BluetoothLERawAdvertisement
	last  time.Time
	held  map[uint64]*held
}

type held struct {
	link *bt.Link // nil while it connects
	stop context.CancelFunc
	told map[uint32]bool
}

// Have gives it the radio, or takes it away with nil. bad says that the radio does not start.
func (p *Proxy) Have(h *bt.Host, bad bool) {
	p.mu.Lock()
	p.radio, p.bad = h, bad
	c := p.conn
	p.mu.Unlock()
	if c != nil {
		_ = c.Send(p.state())
	}
}

// Wants says whether somebody listens, and whether devices should be asked for more.
func (p *Proxy) Wants() (hear, ask bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.conn != nil, p.ask
}

func (p *Proxy) state() *api.BluetoothScannerStateResponse {
	p.mu.Lock()
	defer p.mu.Unlock()
	mode := api.BluetoothScannerMode_BLUETOOTH_SCANNER_MODE_PASSIVE
	if p.ask {
		mode = api.BluetoothScannerMode_BLUETOOTH_SCANNER_MODE_ACTIVE
	}
	s := esphome.ScannerStarting
	if p.radio != nil {
		s = esphome.ScannerRunning
	} else if p.bad {
		s = esphome.ScannerFailed
	}
	return &api.BluetoothScannerStateResponse{State: s, Mode: mode, ConfiguredMode: mode}
}

// Heard passes on what a device said. They go in small batches, or they would fill the line.
func (p *Proxy) Heard(r bt.Report) {
	p.mu.Lock()
	if p.conn == nil {
		p.mu.Unlock()
		return
	}
	p.wait = append(p.wait, &api.BluetoothLERawAdvertisement{Address: r.Addr.Number(), Rssi: int32(r.Signal), AddressType: uint32(r.Kind), Data: r.Data})
	if len(p.wait) < 16 && time.Since(p.last) < 100*time.Millisecond {
		p.mu.Unlock()
		return
	}
	c, all := p.conn, p.wait
	p.wait, p.last = nil, time.Now()
	p.mu.Unlock()
	go func() {
		if err := c.Send(&api.BluetoothLERawAdvertisementsResponse{Advertisements: all}); err != nil {
			p.gone(c)
		}
	}()
}

// gone is Home Assistant having left: nothing it connected stays.
func (p *Proxy) gone(c *esphome.Conn) {
	p.mu.Lock()
	if p.conn != c {
		p.mu.Unlock()
		return
	}
	p.conn, p.wait = nil, nil
	all := p.held
	p.held = nil
	p.mu.Unlock()
	for _, h := range all {
		h.stop()
	}
	if p.Want != nil {
		p.Want(false, false)
	}
}

// Handle is Home Assistant asking something.
func (p *Proxy) Handle(_ context.Context, c *esphome.Conn, msg proto.Message) error {
	switch m := msg.(type) {
	case *api.SubscribeBluetoothLEAdvertisementsRequest:
		p.mu.Lock()
		old := p.conn
		p.mu.Unlock()
		if old != nil && old != c {
			p.gone(old)
		}
		p.mu.Lock()
		p.conn = c
		ask := p.ask
		p.mu.Unlock()
		if p.Want != nil {
			go p.Want(true, ask)
		}
		return c.Send(p.state())
	case *api.UnsubscribeBluetoothLEAdvertisementsRequest:
		go p.gone(c)
	case *api.BluetoothScannerSetModeRequest:
		ask := m.GetMode() == api.BluetoothScannerMode_BLUETOOTH_SCANNER_MODE_ACTIVE
		p.mu.Lock()
		changed, on := p.ask != ask, p.conn != nil
		p.ask = ask
		p.mu.Unlock()
		if changed && on && p.Want != nil {
			go p.Want(true, ask)
		}
		return c.Send(p.state())
	case *api.SubscribeBluetoothConnectionsFreeRequest:
		return c.Send(p.free())
	case *api.BluetoothDeviceRequest:
		p.device(c, m)
	case *api.BluetoothGATTGetServicesRequest:
		p.with(c, m.GetAddress(), 0, func(ctx context.Context, l *bt.Link) error { return p.services(ctx, c, m.GetAddress(), l) })
	case *api.BluetoothGATTReadRequest:
		p.read(c, m.GetAddress(), m.GetHandle())
	case *api.BluetoothGATTReadDescriptorRequest:
		p.read(c, m.GetAddress(), m.GetHandle())
	case *api.BluetoothGATTWriteRequest:
		p.write(c, m.GetAddress(), m.GetHandle(), m.GetData(), m.GetResponse())
	case *api.BluetoothGATTWriteDescriptorRequest:
		p.write(c, m.GetAddress(), m.GetHandle(), m.GetData(), true)
	case *api.BluetoothGATTNotifyRequest: // what makes the device tell is a write of Home Assistant's own
		p.mu.Lock()
		h := p.held[m.GetAddress()]
		if h != nil {
			h.told[m.GetHandle()] = m.GetEnable()
		}
		p.mu.Unlock()
		if h == nil {
			return c.Send(&api.BluetoothGATTErrorResponse{Address: m.GetAddress(), Handle: m.GetHandle(), Error: notConnected})
		}
		return c.Send(&api.BluetoothGATTNotifyResponse{Address: m.GetAddress(), Handle: m.GetHandle()})
	case *api.BluetoothSetConnectionParamsRequest:
		p.with(c, m.GetAddress(), 0, func(_ context.Context, l *bt.Link) error {
			err := l.Timing(uint16(m.GetMinInterval()), uint16(m.GetMaxInterval()), uint16(m.GetLatency()), uint16(m.GetTimeout()))
			return c.Send(&api.BluetoothSetConnectionParamsResponse{Address: m.GetAddress(), Error: number(err)})
		})
	}
	return nil
}

func (p *Proxy) free() *api.BluetoothConnectionsFreeResponse {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := &api.BluetoothConnectionsFreeResponse{Limit: Links}
	for a := range p.held {
		r.Allocated = append(r.Allocated, a)
	}
	slices.Sort(r.Allocated)
	if p.radio != nil {
		r.Free = uint32(max(0, Links-len(p.held)))
	}
	return r
}

// The numbers ESPHome's own devices use, which Home Assistant knows.
const (
	notConnected = -1
	noRoom       = 0x80
	general      = 0x85
	notInTime    = 0x08
)

func number(err error) int32 {
	var f bt.Fault
	var r bt.Refusal
	switch {
	case err == nil:
		return 0
	case errors.As(err, &r):
		return int32(r)
	case errors.As(err, &f):
		return int32(f)
	case errors.Is(err, context.DeadlineExceeded):
		return notInTime
	}
	return general
}

func (p *Proxy) device(c *esphome.Conn, m *api.BluetoothDeviceRequest) {
	at := m.GetAddress()
	switch m.GetRequestType() {
	case api.BluetoothDeviceRequestType_BLUETOOTH_DEVICE_REQUEST_TYPE_DISCONNECT:
		p.mu.Lock()
		h := p.held[at]
		p.mu.Unlock()
		if h == nil {
			go c.Send(&api.BluetoothDeviceConnectionResponse{Address: at})
			return
		}
		h.stop()
	case api.BluetoothDeviceRequestType_BLUETOOTH_DEVICE_REQUEST_TYPE_PAIR:
		p.with(c, at, 0, func(ctx context.Context, l *bt.Link) error {
			err := l.Pair(ctx)
			if err != nil {
				slog.Info("Bluetooth pairing did not work", "err", err)
			}
			return c.Send(&api.BluetoothDevicePairingResponse{Address: at, Paired: err == nil, Error: number(err)})
		})
	case api.BluetoothDeviceRequestType_BLUETOOTH_DEVICE_REQUEST_TYPE_UNPAIR:
		p.mu.Lock()
		r := p.radio
		p.mu.Unlock()
		if r != nil {
			r.Forget(bt.AddrOf(at))
		}
		go c.Send(&api.BluetoothDeviceUnpairingResponse{Address: at, Success: r != nil})
	case api.BluetoothDeviceRequestType_BLUETOOTH_DEVICE_REQUEST_TYPE_CLEAR_CACHE: // nothing is kept
		go c.Send(&api.BluetoothDeviceClearCacheResponse{Address: at, Success: true})
	default:
		p.connect(c, at, byte(m.GetAddressType()))
	}
}

func (p *Proxy) connect(c *esphome.Conn, at uint64, kind byte) {
	p.mu.Lock()
	r := p.radio
	if h := p.held[at]; h != nil { // it is, or will be told when it is
		l := h.link
		p.mu.Unlock()
		if l != nil {
			go c.Send(&api.BluetoothDeviceConnectionResponse{Address: at, Connected: true, Mtu: uint32(l.GATT().MTU())})
		}
		return
	}
	if r == nil || len(p.held) >= Links || p.conn != c {
		p.mu.Unlock()
		go c.Send(&api.BluetoothDeviceConnectionResponse{Address: at, Error: noRoom})
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	h := &held{stop: stop, told: map[uint32]bool{}}
	if p.held == nil {
		p.held = map[uint64]*held{}
	}
	p.held[at] = h
	p.mu.Unlock()
	go func() {
		defer stop()
		_ = c.Send(p.free())
		err := p.hold(ctx, c, r, h, at, kind)
		p.mu.Lock()
		if p.held[at] == h {
			delete(p.held, at)
		}
		p.mu.Unlock()
		_ = c.Send(&api.BluetoothDeviceConnectionResponse{Address: at, Error: number(err)})
		_ = c.Send(p.free())
	}()
}

// hold connects to a device and stays until either side ends it.
func (p *Proxy) hold(ctx context.Context, c *esphome.Conn, r *bt.Host, h *held, at uint64, kind byte) error {
	try, end := context.WithTimeout(ctx, 20*time.Second)
	defer end()
	l, err := r.Connect(try, bt.AddrOf(at), kind)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	defer l.Close()
	news := make(chan *api.BluetoothGATTNotifyDataResponse, 200)
	l.GATT().Told(func(handle uint16, b []byte) {
		p.mu.Lock()
		want := h.told[uint32(handle)]
		p.mu.Unlock()
		if want {
			select {
			case news <- &api.BluetoothGATTNotifyDataResponse{Address: at, Handle: uint32(handle), Data: b}:
			default: // it tells faster than the network takes it
			}
		}
	})
	go func() {
		for {
			select {
			case m := <-news:
				_ = c.Send(m)
			case <-l.Done():
				return
			}
		}
	}()
	if err := l.GATT().Agree(try); err != nil {
		return err
	}
	if r.Knows(l.Addr) {
		if err := l.Pair(try); err != nil {
			slog.Info("A paired Bluetooth device does not take the key", "err", err)
		}
	}
	p.mu.Lock()
	h.link = l
	p.mu.Unlock()
	if err := c.Send(&api.BluetoothDeviceConnectionResponse{Address: at, Connected: true, Mtu: uint32(l.GATT().MTU())}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return nil
	case <-l.Done():
		return l.Why()
	}
}

// with does something with a connection there is already.
func (p *Proxy) with(c *esphome.Conn, at uint64, handle uint32, f func(context.Context, *bt.Link) error) {
	p.mu.Lock()
	var l *bt.Link
	if h := p.held[at]; h != nil {
		l = h.link
	}
	p.mu.Unlock()
	go func() {
		if l == nil {
			_ = c.Send(&api.BluetoothGATTErrorResponse{Address: at, Handle: handle, Error: notConnected})
			return
		}
		ctx, stop := context.WithTimeout(context.Background(), 40*time.Second)
		defer stop()
		if err := f(ctx, l); err != nil {
			_ = c.Send(&api.BluetoothGATTErrorResponse{Address: at, Handle: handle, Error: number(err)})
		}
	}()
}

func (p *Proxy) read(c *esphome.Conn, at uint64, handle uint32) {
	p.with(c, at, handle, func(ctx context.Context, l *bt.Link) error {
		b, err := l.GATT().Read(ctx, uint16(handle))
		if err != nil {
			return err
		}
		return c.Send(&api.BluetoothGATTReadResponse{Address: at, Handle: handle, Data: b})
	})
}

func (p *Proxy) write(c *esphome.Conn, at uint64, handle uint32, b []byte, answer bool) {
	p.with(c, at, handle, func(ctx context.Context, l *bt.Link) error {
		if err := l.GATT().Write(ctx, uint16(handle), b, answer); err != nil {
			return err
		}
		return c.Send(&api.BluetoothGATTWriteResponse{Address: at, Handle: handle})
	})
}

func (p *Proxy) services(ctx context.Context, c *esphome.Conn, at uint64, l *bt.Link) error {
	all, err := l.GATT().Services(ctx)
	if err != nil {
		return err
	}
	for _, s := range all {
		out := &api.BluetoothGATTService{Uuid: s.UUID.Halves(), Handle: uint32(s.Handle)}
		for _, v := range s.Values {
			ch := &api.BluetoothGATTCharacteristic{Uuid: v.UUID.Halves(), Handle: uint32(v.Handle), Properties: uint32(v.Can)}
			for _, d := range v.More {
				ch.Descriptors = append(ch.Descriptors, &api.BluetoothGATTDescriptor{Uuid: d.UUID.Halves(), Handle: uint32(d.Handle)})
			}
			out.Characteristics = append(out.Characteristics, ch)
		}
		if err := c.Send(&api.BluetoothGATTGetServicesResponse{Address: at, Services: []*api.BluetoothGATTService{out}}); err != nil {
			return err
		}
	}
	return c.Send(&api.BluetoothGATTGetServicesDoneResponse{Address: at})
}
