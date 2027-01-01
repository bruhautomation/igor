package ha

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/go-esphome-device/mdns"

	"github.com/bruhautomation/openigor/internal/lan"
	"github.com/bruhautomation/openigor/internal/settings"
)

// Device is this device as Home Assistant sees it.
type Device struct {
	ID       *Identity
	Info     esphome.Info
	Ents     *esphome.Entities
	Sat      *esphome.VoiceSatellite
	Radio    *Proxy // its Bluetooth, when it has that
	Set      *settings.Store
	Up       func(bool) // Home Assistant came or went
	peers    atomic.Int32
	lastPeer atomic.Value
	serves   atomic.Pointer[esphome.Server]
	rekey    chan struct{}
	mu       sync.Mutex
	show     map[string]func()
}

// NewDevice makes it, with an entity for every setting that asks for one.
func NewDevice(id *Identity, set *settings.Store) *Device {
	d := &Device{ID: id, Ents: esphome.NewEntities(), Sat: &esphome.VoiceSatellite{}, Set: set, show: map[string]func(){}, Up: func(bool) {}, rekey: make(chan struct{}, 1)}
	set.Watch(func(k string) {
		d.mu.Lock()
		f := d.show[k]
		d.mu.Unlock()
		if f != nil {
			f()
		}
	})
	return d
}

// names some settings had before, kept so that what was built on them goes on working.
var names = map[string]string{"voice.mute": "mic_mute", "bright.auto": "screen_auto_brightness", "photos.every": "slideshow_interval", "saver.after": "slideshow_screensaver_idle", "look.color": "screen_theme"}

// Custom is what Home Assistant is told of a color that has no name.
const Custom = "Custom"

var icons = map[string]string{"screensaver": "mdi:image-multiple", "display": "mdi:brightness-6", "night": "mdi:weather-night", "home": "mdi:home-clock", "voice": "mdi:microphone", "camera": "mdi:camera", "intercom": "mdi:deskphone", "sound": "mdi:volume-high", "lights": "mdi:circle-outline", "gestures": "mdi:gesture-swipe"}

// Entity is what a setting is called in Home Assistant.
func Entity(def settings.Def) (object, name, icon string) {
	if object = names[def.Key]; object == "" {
		object = strings.ReplaceAll(def.Key, ".", "_")
	}
	name = def.Name
	if def.Group == "lights" && def.Key != "lights.on" {
		name = "Lights: " + strings.ToLower(def.Name[:1]) + def.Name[1:]
	}
	if def.Group == "screensaver" && def.Key != "saver.on" {
		name = "Screensaver: " + strings.ToLower(def.Name[:1]) + def.Name[1:]
	}
	return object, name, icons[def.Group]
}

// AddSettings offers the settings that are Home Assistant's business too.
func (d *Device) AddSettings() error {
	for _, def := range d.Set.Defs() {
		if !def.HA {
			continue
		}
		def := def
		object, name, icon := Entity(def)
		base := func() esphome.Base {
			return esphome.Base{ObjectID: object, Name: name, Icon: icon, Category: esphome.CategoryConfig}
		}
		take := func(v any) {
			if err := d.Set.Set(def.Key, v); err != nil {
				slog.Warn("Home Assistant asked for what cannot be", "setting", def.Key, "err", err)
			}
		}
		var ent esphome.Entity
		var show func()
		switch def.Kind {
		case settings.Switch:
			e := &esphome.Switch{Base: base(), OnCommand: func(v bool) { take(v) }}
			ent, show = e, func() { e.Set(d.Set.Is(def.Key)) }
		case settings.Range:
			e := &esphome.Number{Base: base(), Min: def.Min, Max: def.Max, Step: def.Step, Unit: def.Unit, OnCommand: func(v float32) { take(float64(v)) }}
			ent, show = e, func() { e.Set(float32(d.Set.Num(def.Key))) }
		case settings.Choice, settings.Color:
			var o []string
			for _, p := range def.Options {
				o = append(o, p.Name)
			}
			if def.Kind == settings.Color {
				o = append(o, Custom)
			}
			e := &esphome.Select{Base: base(), Options: o, OnCommand: func(v string) {
				if i := slices.Index(o, v); i >= 0 && i < len(def.Options) {
					take(def.Options[i].Value)
				}
			}}
			ent, show = e, func() {
				v := d.Set.Str(def.Key)
				for _, p := range def.Options {
					if p.Value == v {
						e.Set(p.Name)
						return
					}
				}
				if def.Kind == settings.Color {
					e.Set(Custom)
				}
			}
		default:
			continue
		}
		if err := d.Ents.Add(ent); err != nil {
			return err
		}
		show()
		d.show[def.Key] = show
	}
	return nil
}

// Again has Home Assistant connect once more, for what it asks only then, such as the wake words there are.
func (d *Device) Again() {
	if s := d.serves.Load(); s != nil {
		s.Reconnect()
	}
}

// Forget lets go of the Home Assistant the device belongs to: whichever adds it next has it. Its settings stay.
func (d *Device) Forget() error {
	if err := d.ID.forget(); err != nil {
		return err
	}
	slog.Info("The device forgot its Home Assistant, and can be added again")
	d.afresh()
	return nil
}

// afresh has the device served anew, with the key it has now.
// Lend tells Home Assistant anew whether it may use the Bluetooth here.
func (d *Device) Lend(on bool) {
	d.mu.Lock()
	d.Info.BluetoothFeatures = 0
	if on {
		d.Info.BluetoothFeatures = RadioCan
	}
	d.mu.Unlock()
	d.afresh()
}

func (d *Device) handlers() []esphome.Handler {
	out := []esphome.Handler{d.Ents, d.Sat}
	if d.Radio != nil {
		out = append(out, d.Radio)
	}
	return out
}

func (d *Device) info() esphome.Info {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.Info
}

func (d *Device) afresh() {
	select {
	case d.rekey <- struct{}{}:
	default:
	}
}

// Peer is the address Home Assistant last came from.
func (d *Device) Peer() string { s, _ := d.lastPeer.Load().(string); return s }

type counted struct {
	net.Conn
	d    *Device
	once sync.Once
}

func (c *counted) Close() error {
	c.once.Do(func() {
		if c.d.peers.Add(-1) == 0 {
			c.d.Up(false)
		}
	})
	return c.Conn.Close()
}

type door struct {
	net.Listener
	d *Device
}

func (l *door) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.d.peers.Add(1)
	if host, _, err := net.SplitHostPort(c.RemoteAddr().String()); err == nil {
		l.d.lastPeer.Store(host)
	}
	return &counted{Conn: c, d: l.d}, nil
}

// Run serves Home Assistant until ctx is done.
func (d *Device) Run(ctx context.Context) {
	var adv io.Closer
	var had string
	stopAdv := func() {
		if adv != nil {
			_ = adv.Close()
			adv = nil
		}
	}
	defer stopAdv()
	go func() { // the name on the network follows the address
		for t := time.NewTicker(5 * time.Second); ; {
			ips := Addresses()
			now := strings.Join(ips, " ")
			if d.ID.Paired() {
				now += " paired"
			}
			if now != had && len(ips) > 0 {
				stopAdv()
				a, err := advertise(mdns.Config{Name: d.Info.Name, FriendlyName: d.Info.FriendlyName, Port: 6053, MACAddress: d.Info.MACAddress, Version: d.Info.Version,
					Platform: "OpenIgor", Board: d.Info.Model, Network: "wifi", Encrypted: d.ID.Paired(), Provisionable: !d.ID.Paired(), IPs: parsed(ips)})
				if err != nil {
					slog.Warn("The device could not say its name on the network", "err", err)
				} else {
					adv, had = a, now
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	for ctx.Err() == nil {
		run, stop := context.WithCancel(ctx)
		srv := &esphome.Server{Info: d.info(), PSK: d.ID.key(), WriteTimeout: 10 * time.Second, Handler: esphome.Chain(d.handlers()...), Logger: slog.Default().With("part", "esphome")}
		if !d.ID.Paired() {
			srv.OnSetEncryptionKey = func(k esphome.PSK) error {
				if err := d.ID.take(k); err != nil {
					return err
				}
				slog.Info("A Home Assistant added this device")
				time.AfterFunc(2*time.Second, d.afresh)
				return nil
			}
		}
		d.serves.Store(srv)
		srv.OnSubscribed = func() { d.Up(true) }
		go func() {
			select {
			case <-d.rekey:
				stop()
			case <-run.Done():
			}
		}()
		ln, err := (&net.ListenConfig{KeepAlive: 20 * time.Second}).Listen(run, "tcp", ":6053")
		if err == nil {
			err = srv.Serve(run, &door{ln, d})
			_ = ln.Close()
		}
		if ctx.Err() == nil && run.Err() == nil {
			slog.Error("Serving Home Assistant ended", "err", err)
			time.Sleep(3 * time.Second)
		}
		_ = srv.Close()
		stop()
	}
}

// Addresses are the device's own on its network. Some devices also have one for the other end of their USB cable,
// which nobody else can reach and Home Assistant must not be told.
func Addresses() []string {
	if lan.Told() {
		return lan.Addresses()
	}
	all, _ := net.Interfaces()
	b, _ := os.ReadFile("/proc/net/route")
	have := map[string][]net.Addr{}
	for _, i := range all {
		if i.Flags&net.FlagUp != 0 {
			have[i.Name], _ = i.Addrs()
		}
	}
	return reachable(have, string(b))
}

// reachable picks the addresses of the interface that leads out of the house. Without one, those of all but USB.
func reachable(have map[string][]net.Addr, routes string) (out []string) {
	way := ""
	for _, l := range strings.Split(routes, "\n") {
		if f := strings.Fields(l); len(f) > 2 && f[1] == "00000000" && len(have[f[0]]) > 0 {
			way = f[0]
			break
		}
	}
	for _, name := range slices.Sorted(maps.Keys(have)) {
		if way != "" && name != way || strings.HasPrefix(name, "usb") || strings.HasPrefix(name, "rndis") {
			continue
		}
		for _, a := range have[name] {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
				out = append(out, n.IP.String())
			}
		}
	}
	return out
}

func parsed(ips []string) (out []net.IP) {
	for _, s := range ips {
		out = append(out, net.ParseIP(s))
	}
	return out
}
