#!/usr/bin/env python3
"""Step 0 of secure connection setup: make the clock trustworthy before certificates.

Certificates are valid from "now". A wrong clock makes them not-yet-valid or
expired on the other PC. Three choices:
  1 use the existing time (shown, and you confirm it)
  2 use an NTP server you name (systemd-timesyncd drop-in)
  3 make this server the clock for the site (chrony; needs the package)
Nothing here runs sudo for you. Every change is printed first as exact commands.
No package is bundled and nothing is downloaded.
"""
import argparse
import datetime
import json
import re
import shutil
import subprocess
import sys

DROPIN = '/etc/systemd/timesyncd.conf.d/hexthings.conf'
CHRONY_CONF = '/etc/chrony/conf.d/hexthings-server.conf'
HOST_RE = re.compile(r'^(?=.{1,253}$)([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$')
SUBNET_RE = re.compile(r'^\d{1,3}(\.\d{1,3}){3}/\d{1,2}$')


def run(cmd):
    return subprocess.run(cmd, capture_output=True, text=True, timeout=15)


def parse_show(text):
    out = {}
    for line in text.splitlines():
        if '=' in line:
            k, v = line.split('=', 1)
            out[k.strip()] = v.strip()
    return out


def status(runner=run):
    """Current clock facts from timedatectl. Unknown stays unknown."""
    try:
        r = runner(['timedatectl', 'show'])
        facts = parse_show(r.stdout) if r.returncode == 0 else {}
    except (OSError, subprocess.SubprocessError):
        facts = {}
    synced = facts.get('NTPSynchronized')
    return {
        'now_utc': datetime.datetime.now(datetime.timezone.utc).strftime('%Y-%m-%d %H:%M:%S UTC'),
        'timezone': facts.get('Timezone', 'unknown'),
        'synchronized': True if synced == 'yes' else (False if synced == 'no' else None),
        'chrony_installed': shutil.which('chronyd') is not None,
    }


def valid_server(name):
    if not isinstance(name, str) or not HOST_RE.match(name):
        return False
    parts = name.split('.')
    if all(p.isdigit() for p in parts):  # dotted IPv4 literal
        return len(parts) == 4 and all(0 <= int(p) <= 255 for p in parts)
    return True


def plan_ntp(server):
    """Exact commands for choice 2. Raises on an invalid name."""
    if not valid_server(server):
        raise ValueError('Enter a host name or IPv4 address for the NTP server.')
    return {
        'choice': 2,
        'needs_sudo': True,
        'file': DROPIN,
        'content': '[Time]\nNTP=%s\n' % server,
        'commands': [
            'sudo mkdir -p /etc/systemd/timesyncd.conf.d',
            "printf '[Time]\\nNTP=%s\\n' | sudo tee %s" % (server, DROPIN),
            'sudo timedatectl set-ntp true',
            'sudo systemctl restart systemd-timesyncd',
            'timedatectl show -p NTPSynchronized',
        ],
    }


def plan_server_clock(subnet, chrony_present):
    """Choice 3: this server serves time to the site subnet. Needs chrony."""
    if not isinstance(subnet, str) or not SUBNET_RE.match(subnet) or int(subnet.split('/')[1]) > 32 \
            or any(int(x) > 255 for x in subnet.split('/')[0].split('.')):
        raise ValueError('Enter the site network as a.b.c.d/nn, for example 192.168.1.0/24.')
    if not chrony_present:
        return {
            'choice': 3, 'blocked': True,
            'message': ('Chrony is not installed on this server. This tool does not bundle or download it. '
                        'If the server has internet: sudo apt install chrony. '
                        'If it is offline: on another PC with internet, open the Ubuntu package page for "chrony" '
                        'matching your Ubuntu release and CPU (amd64), download the chrony .deb and any missing '
                        'dependency .debs it lists, copy them to the server by USB, then run: sudo apt install ./chrony_*.deb . '
                        'Then run this step again.'),
        }
    return {
        'choice': 3, 'blocked': False, 'needs_sudo': True, 'file': CHRONY_CONF,
        'content': 'local stratum 10\nallow %s\n' % subnet,
        'commands': [
            "printf 'local stratum 10\\nallow %s\\n' | sudo tee %s" % (subnet, CHRONY_CONF),
            'sudo systemctl enable --now chrony',
            'sudo systemctl restart chrony',
            'chronyc tracking',
        ],
        'note': 'Only the shown time source. If this server clock is wrong, every PC will follow it. Check the time above first.',
    }


def edge_time_source_command(server_address):
    """Windows side, shown first by the setup exe, never silent. Needs admin."""
    if not valid_server(server_address):
        raise ValueError('Secure server address is not valid.')
    return [
        'w32tm /config /manualpeerlist:"%s" /syncfromflags:manual /reliable:no /update' % server_address,
        'net stop w32time & net start w32time',
        'w32tm /resync',
    ]


def certificates_allowed(state, confirmed_time=False):
    """Gate: refuse unless the clock is synced or the person confirmed the shown time."""
    if state.get('synchronized') is True:
        return True, 'Clock is synchronized.'
    if confirmed_time is True:
        return True, 'You confirmed the shown time: %s.' % state['now_utc']
    return False, ('The clock is not confirmed. Pick a time option in step 0, or confirm that %s is correct.' % state['now_utc'])


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    sub = ap.add_subparsers(dest='cmd', required=True)
    sub.add_parser('status')
    n = sub.add_parser('plan-ntp'); n.add_argument('server')
    c = sub.add_parser('plan-server-clock'); c.add_argument('subnet')
    a = ap.parse_args()
    try:
        if a.cmd == 'status':
            out = status()
        elif a.cmd == 'plan-ntp':
            out = plan_ntp(a.server)
        else:
            out = plan_server_clock(a.subnet, status()['chrony_installed'])
    except ValueError as e:
        print(str(e), file=sys.stderr); return 1
    print(json.dumps(out, indent=1)); return 0


if __name__ == '__main__':
    sys.exit(main())
