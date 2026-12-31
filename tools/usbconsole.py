#!/usr/bin/env python3
"""A root console over USB. On Linux and Mac it is a serial port; Windows gives some devices its Android driver
instead, and they are spoken to as they are, with no driver changed.

    usbconsole.py                          which devices are there
    usbconsole.py <serial> run '<command>' [seconds]
    usbconsole.py <serial> put <file> <where on the device>
    usbconsole.py <serial> get <file on the device> <file here>

<serial> may be its first letters. Commands run as root: this is for the owner of the device.
"""
import base64, ctypes as c, hashlib, os, re, sys, time, uuid
from ctypes import wintypes as w

ADB = '{F72FE0D4-CBCB-407D-8814-9ED673D0DD6B}'


class GUID(c.Structure):
    _fields_ = [('b', c.c_ubyte * 16)]


class Pipe(c.Structure):
    _fields_ = [('type', c.c_int), ('id', c.c_ubyte), ('most', c.c_ushort), ('every', c.c_ubyte)]


class Setup(c.Structure):
    _pack_ = 1
    _fields_ = [('kind', c.c_ubyte), ('request', c.c_ubyte), ('value', c.c_ushort), ('index', c.c_ushort), ('length', c.c_ushort)]


def windows():
    cm = c.WinDLL('cfgmgr32')
    g = GUID.from_buffer_copy(uuid.UUID(ADB).bytes_le)
    n = w.ULONG()
    cm.CM_Get_Device_Interface_List_SizeW(c.byref(n), c.byref(g), None, 0)
    b = c.create_unicode_buffer(max(n.value, 1))
    cm.CM_Get_Device_Interface_ListW(c.byref(g), None, b, n, 0)
    out = {}
    for p in b[:].split('\0'):
        m = re.search(r'usb#vid_[0-9a-f]+&pid_[0-9a-f]+#([^#&]+)#', p, re.I)
        if m:
            out[m.group(1).upper()] = p
    return out


class Talk:
    """What can be done over any console, once it can be read and written."""

    def __enter__(self):
        return self

    def __exit__(self, *_):
        self.close()

    def run(self, command, seconds=20):
        """What a command says, and how it ended."""
        mark = 'IGOR%d' % (time.time_ns() % 10**9)
        self.write(b'\x03\n')
        time.sleep(.2)
        while self.read():
            pass
        # The mark is put together on the device, so that the console's own echo of the line does not look like it.
        whole = 'stty -echo 2>/dev/null; echo %s""A; ( %s\n) </dev/null 2>&1; echo %s""Z$?\n' % (mark, command, mark)
        self.write(whole.encode())
        got, end = bytearray(), time.time() + seconds
        while time.time() < end:
            new = self.read()
            got += new
            # Only what is new is looked through: a whole partition may come this way.
            if not re.search(mark.encode() + rb'Z\d+\r?\n', got[-len(new) - 40:]):
                continue
            m = re.search(mark.encode() + rb'A\r?\n(.*?)' + mark.encode() + rb'Z(\d+)', bytes(got), re.S)
            if m:
                return m.group(1).replace(b'\r\n', b'\n').decode('utf-8', 'replace'), int(m.group(2))
        raise TimeoutError('no end after %d s; so far:\n%s' % (seconds, got.decode('utf-8', 'replace')[-2000:]))

    def put(self, here, away):
        data, t0 = open(here, 'rb').read(), time.time()
        want = hashlib.sha256(data).hexdigest()
        self.write(b'\x03\n')
        time.sleep(.2)
        while self.read():
            pass
        # The port takes bytes as they are for exactly as long as the file is.
        self.write(("stty raw -echo; echo GO; timeout %d head -c %d > '%s'; stty sane -echo; sha256sum < '%s'\n" % (60 + len(data) // 20000, len(data), away, away)).encode())
        got, end = b'', time.time() + 10
        while b'GO' not in got.split(b'echo GO')[-1]:
            got += self.read()
            if time.time() > end:
                raise TimeoutError('the device did not get ready: %r' % got[-300:])
        self.write(data)
        got, end = b'', time.time() + 120
        while time.time() < end and not re.search(rb'[0-9a-f]{64}', got):
            got += self.read()
        if want.encode() not in got:
            sys.exit('It arrived damaged; try again')
        return time.time() - t0

    def get(self, away, here):
        out, _ = self.run("sha256sum < '%s'; base64 < '%s'" % (away, away), 600)
        want, text = out.split('\n', 1)
        data = base64.b64decode(text)
        if hashlib.sha256(data).hexdigest() != want.split()[0]:
            sys.exit('It arrived damaged; try again')
        with open(here, 'wb') as f:
            f.write(data)


class Windows(Talk):
    def __init__(self, serial):
        all_ = [(s, p) for s, p in windows().items() if s.startswith(serial.upper())]
        if len(all_) != 1:
            sys.exit('%d devices are called %s' % (len(all_), serial))
        self.k = c.WinDLL('kernel32', use_last_error=True)
        self.u = c.WinDLL('winusb', use_last_error=True)
        self.k.CreateFileW.restype = c.c_void_p
        self.k.CreateFileW.argtypes = [w.LPCWSTR, w.DWORD, w.DWORD, c.c_void_p, w.DWORD, w.DWORD, c.c_void_p]
        self.f = self.k.CreateFileW(all_[0][1], 0xC0000000, 3, None, 3, 0x40000080, None)
        if self.f in (None, c.c_void_p(-1).value):
            sys.exit('It did not open: error %d. Is another program using it?' % c.get_last_error())
        self.h = c.c_void_p()
        if not self.u.WinUsb_Initialize(c.c_void_p(self.f), c.byref(self.h)):
            sys.exit('Not a USB device this can speak to: error %d' % c.get_last_error())
        self.data = c.c_void_p()
        if not self.u.WinUsb_GetAssociatedInterface(self.h, 0, c.byref(self.data)):
            self.data = self.h
        self.inp = self.out = None
        for i in range(8):
            p = Pipe()
            if not self.u.WinUsb_QueryPipe(self.data, 0, i, c.byref(p)):
                break
            if p.type == 2:
                if p.id & 0x80:
                    self.inp = p.id
                else:
                    self.out = p.id
        if None in (self.inp, self.out):
            sys.exit('There is no console on it')
        for pipe in (self.inp, self.out):
            ms = w.ULONG(400 if pipe == self.inp else 8000)
            self.u.WinUsb_SetPipePolicy(self.data, pipe, 3, 4, c.byref(ms))
        s = Setup(0x21, 0x22, 3, 0, 0)
        got = w.ULONG()
        self.u.WinUsb_ControlTransfer(self.h, s, None, 0, c.byref(got), None)

    def close(self):
        """Lets go of the port: only one can have it at a time."""
        self.u.WinUsb_Free(self.h)
        self.k.CloseHandle(c.c_void_p(self.f))

    def read(self):
        b = c.create_string_buffer(16384)
        n = w.ULONG()
        self.u.WinUsb_ReadPipe(self.data, self.inp, b, len(b), c.byref(n), None)
        return b.raw[:n.value]

    def write(self, data):
        for i in range(0, len(data), 4096):
            n = w.ULONG()
            part = data[i:i + 4096]
            if not self.u.WinUsb_WritePipe(self.data, self.out, part, len(part), c.byref(n), None):
                raise OSError('the console takes nothing: error %d' % c.get_last_error())


class Port(Talk):
    """Where the console is a serial port: Linux and Mac."""

    def __init__(self, serial):
        import termios
        all_ = [p for s, p in ports().items() if s.startswith(serial.upper())]
        if len(all_) != 1:
            sys.exit('%d devices are called %s' % (len(all_), serial))
        try:
            self.f = os.open(all_[0], os.O_RDWR | os.O_NOCTTY | os.O_NONBLOCK)
        except PermissionError:
            sys.exit('This user may not use %s. On Linux: sudo usermod -aG dialout $USER, then log in again' % all_[0])
        a = termios.tcgetattr(self.f)
        a[0] = a[1] = a[3] = 0
        a[2] = termios.CS8 | termios.CREAD | termios.CLOCAL
        termios.tcsetattr(self.f, termios.TCSANOW, a)

    def close(self):
        os.close(self.f)

    def read(self):
        import select
        if not select.select([self.f], [], [], .4)[0]:
            return b''
        return os.read(self.f, 16384)

    def write(self, data):
        import select
        while data:
            if not select.select([], [self.f], [], 8)[1]:
                raise OSError('the console takes nothing')
            data = data[os.write(self.f, data[:4096]):]


def ports():
    """The serial ports of devices that say what they are: by their serial numbers."""
    import glob
    out = {}
    for t in glob.glob('/sys/class/tty/ttyACM*'):
        try:
            with open(os.path.realpath(t + '/device') + '/../serial') as f:
                out[f.read().strip().upper()] = '/dev/' + os.path.basename(t)
        except OSError:
            pass
    for t in glob.glob('/dev/cu.usbmodem*'):    # a Mac puts a digit after the serial number
        out[t[len('/dev/cu.usbmodem'):].upper()] = t
    return out


def serial_ports(ids):
    """The serial ports whose USB maker and product is one of these, such as 303a:1001."""
    import glob, subprocess
    ids = {i.lower() for i in ids}
    if os.name == 'nt':
        import winreg as r
        out = []

        def values(path):
            try:
                with r.OpenKey(r.HKEY_LOCAL_MACHINE, path) as k:
                    return [r.EnumValue(k, i)[:2] for i in range(r.QueryInfoKey(k)[1])]
            except OSError:
                return []

        def keys(path):
            try:
                with r.OpenKey(r.HKEY_LOCAL_MACHINE, path) as k:
                    return [r.EnumKey(k, i) for i in range(r.QueryInfoKey(k)[0])]
            except OSError:
                return []

        here = {v for _, v in values(r'HARDWARE\DEVICEMAP\SERIALCOMM')}    # the registry also remembers those that are gone
        usb = r'SYSTEM\CurrentControlSet\Enum\USB'
        for kind in keys(usb):
            m = re.match(r'VID_(\w{4})&PID_(\w{4})', kind, re.I)
            if m and ('%s:%s' % m.groups()).lower() in ids:
                for one in keys(usb + '\\' + kind):
                    port = dict(values('%s\\%s\\%s\\Device Parameters' % (usb, kind, one))).get('PortName')
                    if port in here and port not in out:
                        out.append(port)
        return sorted(out)
    if sys.platform == 'darwin':    # a port does not say its maker here; that one is plugged in at all, the system does
        try:
            said = subprocess.run(['ioreg', '-p', 'IOUSB', '-l', '-w0'], capture_output=True, text=True, timeout=20).stdout
        except (OSError, subprocess.SubprocessError):
            return []
        return sorted(glob.glob('/dev/cu.usbmodem*')) if any('"idVendor" = %d\n' % int(i[:4], 16) in said for i in ids) else []
    out = []
    for t in sorted(glob.glob('/sys/class/tty/ttyACM*')):
        up = os.path.realpath(t + '/device') + '/../'
        try:
            with open(up + 'idVendor') as v, open(up + 'idProduct') as p:
                if '%s:%s' % (v.read().strip(), p.read().strip()) in ids:
                    out.append('/dev/' + os.path.basename(t))
        except OSError:
            pass
    return out


there, Console = (windows, Windows) if os.name == 'nt' else (ports, Port)


def main():
    a = sys.argv[1:]
    if not a:
        print('\n'.join(there()) or 'none')
    elif len(a) >= 3 and a[1] == 'run':
        out, code = Console(a[0]).run(a[2], int(a[3]) if len(a) > 3 else 20)
        sys.stdout.reconfigure(encoding='utf-8', errors='replace')
        print(out, end='')
        sys.exit(code)
    elif len(a) == 4 and a[1] == 'put':
        print('there after %.0f s' % Console(a[0]).put(a[2], a[3]))
    elif len(a) == 4 and a[1] == 'get':
        Console(a[0]).get(a[2], a[3])
    else:
        sys.exit(__doc__)


if __name__ == '__main__':
    main()
