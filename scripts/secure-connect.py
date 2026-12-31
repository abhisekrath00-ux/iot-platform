#!/usr/bin/env python3
"""Guided "Secure connection setup" for the server: one flow behind a window and a terminal menu.

Steps: 0 Time, 1 Address, 2 Create certificates, 3 Prepare, 4 Activate.
Every step shows what it will do first. Nothing is applied silently.
Honest limit: activation holds NO database-level writer fence (writers are
stopped and a verified backup is taken, nothing more).
"""
import datetime
import importlib.util
import ipaddress
import json
import os
import pathlib
import socket
import subprocess
import sys

sys.dont_write_bytecode = True
HERE = pathlib.Path(__file__).resolve().parent


def load(name):
    spec = importlib.util.spec_from_file_location(name.replace('-', '_'), HERE / (name + '.py'))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


TIME = load('secure-time-setup')
CERTS = load('secure-tls-certs')
STATE = load('secure-state')

NO_FENCE = ('No database-level writer fence is held during activation. Writers are stopped and a verified '
            'backup is taken first. Any failure restores the previous setup automatically.')


def detect_ip():
    """Best guess of this server's LAN IPv4. No packet is sent. Empty when unknown."""
    try:
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
            s.connect(('10.255.255.255', 1))
            guess = s.getsockname()[0]
    except OSError:
        return ''
    try:
        return validate_address(guess)
    except ValueError:
        return ''


def validate_address(value):
    """The secure server address: one private IPv4 address. Never 0.0.0.0, loopback or public."""
    try:
        ip = ipaddress.IPv4Address((value or '').strip())
    except ValueError:
        raise ValueError('Enter this server\'s IPv4 address, for example 192.168.1.20.')
    if ip.is_unspecified or ip.is_loopback or ip.is_link_local or ip.is_multicast or not ip.is_private:
        raise ValueError('Use a private LAN or VPN address (192.168.x.x, 10.x.x.x, 172.16-31.x.x). Public and 0.0.0.0 are refused.')
    return str(ip)


def tls_state(root):
    """Dashboard/readiness truth: 'active', 'not active', or 'needs recovery'. Read-only."""
    directory = pathlib.Path(root) / '.secure-deployment'
    journal = directory / 'journal.json'
    if directory.is_symlink() or journal.is_symlink():
        return 'needs recovery'
    if not directory.exists() or not journal.exists():
        return 'not active'
    try:
        value = json.loads(journal.read_text())
    except (OSError, ValueError):
        return 'needs recovery'
    phase = value.get('phase')
    if phase == 'committed' and value.get('kind', 'transport_only') == 'transport_only' and (directory / 'selected.json').is_file():
        return 'active'
    if phase in {'restored'}:
        return 'not active'
    return 'needs recovery'


class Flow:
    def __init__(self, root, runner=None, clock=None):
        self.root = pathlib.Path(root).resolve()
        self.run = runner or (lambda cmd, **kw: subprocess.run(cmd, capture_output=True, text=True, timeout=120, **kw))
        self.stamp = (clock or (lambda: datetime.datetime.now().strftime('%Y%m%d-%H%M%S')))()
        self.address = None
        self.host = None
        self.certs = None
        self.bundle = None
        self.project = None

    # step 0
    def time_status(self):
        return TIME.status()

    def time_gate(self, confirmed):
        return TIME.certificates_allowed(self.time_status(), confirmed)

    # step 1
    def set_address(self, address, host=None):
        self.address = validate_address(address)
        self.host = (host or '').strip() or self.address
        return self.address

    # step 2
    def gid(self):
        g = os.getgid()
        if g == 0:
            raise ValueError('Run this as your normal user, not root, so keys get a non-root shared group.')
        return g

    def create_certificates(self, confirmed_time=False):
        ok, why = self.time_gate(confirmed_time)
        if not ok:
            raise ValueError(why)
        if not self.address:
            raise ValueError('Enter the secure server address first.')
        out = self.root / ('tls-certs-' + self.stamp)
        self.certs = CERTS.generate(out, self.host, self.gid())
        return self.certs

    # step 3
    def prepare(self):
        if not (self.address and self.certs):
            raise ValueError('Create certificates first.')
        base = self.run(['docker', 'compose', 'config', '--format', 'json'], cwd=str(self.root))
        if base.returncode != 0:
            raise ValueError('Could not read the current Compose setup. Nothing changed.')
        config = json.loads(base.stdout)
        self.project = config.get('name')
        if not self.project:
            raise ValueError('Could not tell the Compose project name. Nothing changed.')
        tmp = self.root / ('.tls-base-' + self.stamp + '.json')
        fd = os.open(tmp, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
        with os.fdopen(fd, 'w') as f:
            f.write(base.stdout)
        try:
            self.bundle = self.root / ('secure-tls-' + self.stamp)
            r = self.run([sys.executable, str(HERE / 'secure-setup.py'), '--base-config', str(tmp), '--bind', self.address,
                          '--host', self.host, '--certs', str(self.certs), '--output', str(self.bundle),
                          '--shared-gid', str(self.gid()), '--confirm-private-route'])
            if r.returncode != 0:
                raise ValueError('Preparation failed: ' + (r.stderr or '').strip()[:300])
        finally:
            tmp.unlink(missing_ok=True)
        r = self.run([sys.executable, str(HERE / 'secure-preflight.py'), '--bundle', str(self.bundle),
                      '--project', self.project, '--root', str(self.root)])
        if r.returncode != 0:
            raise ValueError('Preflight failed, nothing activated: ' + (r.stderr or r.stdout or '').strip()[:300])
        return self.bundle / 'preflight.json'

    # step 4
    def activate(self, confirm):
        act = load('secure-tls-activate')
        return act.activate(self.root, self.project, self.bundle / 'preflight.json', confirm)

    def review_text(self):
        return load('secure-tls-activate').review_text(self.bundle)


def terminal(root):
    """Terminal path of the same flow."""
    f = Flow(root)
    st = f.time_status()
    print('Secure connection setup. Current TLS state: %s.' % tls_state(root))
    print('\nStep 0, time. Server clock: %s (zone %s). Synchronized: %s.' % (st['now_utc'], st['timezone'], {True: 'yes', False: 'no', None: 'unknown'}[st['synchronized']]))
    print('  1 use existing time   2 enter an NTP server   3 make this server the clock')
    choice = input('  Choose 1, 2 or 3: ').strip()
    confirmed = False
    try:
        if choice == '2':
            plan = TIME.plan_ntp(input('  NTP server name or IP: ').strip())
        elif choice == '3':
            plan = TIME.plan_server_clock(input('  Site network (a.b.c.d/nn): ').strip(), st['chrony_installed'])
            if plan.get('blocked'):
                print(plan['message']); return 1
        elif choice == '1':
            plan = None
        else:
            print('Cancelled. Nothing changed.'); return 1
        if plan:
            print('  Run these yourself (sudo shown first, nothing is run for you):')
            for c in plan['commands']:
                print('    ' + c)
            input('  Press Enter after the commands succeeded: ')
        else:
            confirmed = input('  Type YES if %s is correct: ' % st['now_utc']).strip() == 'YES'
        f.set_address(input('Step 1, secure server address [%s]: ' % detect_ip()).strip() or detect_ip())
        f.create_certificates(confirmed)
        print('Certificates created at %s' % f.certs)
        f.prepare()
        print(NO_FENCE)
        f.activate(lambda t: (print(t), input('Type ACTIVATE to continue: ').strip() == 'ACTIVATE')[1])
    except (ValueError, RuntimeError, OSError, KeyError) as e:
        print(str(e), file=sys.stderr); return 1
    print('Secure connection is active.')
    return 0


if __name__ == '__main__':
    if sys.argv[1:] == ['state']:
        print(tls_state(HERE.parent)); sys.exit(0)
    sys.exit(terminal(HERE.parent))
