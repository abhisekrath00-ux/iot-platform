#!/usr/bin/env python3
"""Activate (or recover) a prepared private TLS deployment, transport only.

Route B, stated plainly: this uses the reviewed transport transaction (verified
database backup, own journal, stop writers, full ACL export, staged ACL,
candidate start, acceptance, automatic restore of the previous runtime on any
failure). It does NOT hold the database-level writer fence the application update
path holds. Writers are stopped and a verified backup exists, nothing more.

It changes no application image and no schema. It never generates or replaces a
certificate, key, CA or account, never edits the firewall, and never opens a port
beyond the one private address recorded in the prepared bundle. Acceptance is
real: HTTPS verified against the new CA, TLS MQTT with the service client
certificate, refusal without a client certificate, and the staged full ACL.
"""
import argparse
import importlib.util
import json
import pathlib
import socket
import ssl
import struct
import sys
import time
import urllib.error
import urllib.request

sys.dont_write_bytecode = True
HERE = pathlib.Path(__file__).resolve().parent


def load(name):
    spec = importlib.util.spec_from_file_location(name, HERE / (name + '.py'))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


STATE = load('secure-state')
TRANSACTION = load('secure-transaction')
TRANSPORT = load('secure-transport-docker')

CONFIRM_PHRASE = 'ACTIVATE'
LIMITS = [
    'No database-level writer fence is held during this switch: the writers are stopped and a verified backup is taken, nothing more.',
    'Downtime: API, ingest and MQTT broker restart. Expect a short interruption.',
    'The firewall and your router are not changed. Allow ports 8443 and 8883 for your edge PC yourself if a firewall blocks them.',
    'A later address change needs a new certificate set; it is not edited in place.',
    'No source reading or physical meter is proved by this step.',
]


def review_text(bundle):
    """What the person is asked to confirm. Read from the prepared bundle only."""
    inputs = STATE.read_private(pathlib.Path(bundle) / 'prepare-inputs.json')
    lines = ['Secure connection: ready to activate.',
             'Address: %s (HTTPS 8443 and MQTT 8883, this address only, never 0.0.0.0).' % inputs['bind'],
             'Certificate name: %s.' % inputs['host'],
             'What changes: mosquitto, web (HTTPS front), api and ingest restart on the prepared TLS settings.',
             'What stays: images, database, schema, users, devices, existing data.',
             'Safety: a database backup is taken and checked first; any failure restores the previous runtime automatically.']
    return '\n'.join(lines + ['Limits:'] + ['  - ' + item for item in LIMITS])


# ---- real acceptance -------------------------------------------------------

def _client_context(ca_file, cert=None, key=None):
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    ctx.minimum_version = ssl.TLSVersion.TLSv1_2
    ctx.check_hostname = True
    ctx.verify_mode = ssl.CERT_REQUIRED
    ctx.load_verify_locations(cafile=str(ca_file))
    if cert:
        ctx.load_cert_chain(str(cert), str(key))
    return ctx


def https_status(host, port, certs, path, timeout=10, name=None):
    """Status of an HTTPS GET to `host`, verified against the new HTTPS CA and the certificate name `name`."""
    ctx = _client_context(pathlib.Path(certs) / 'https-ca.crt')
    with socket.create_connection((host, port), timeout=timeout) as raw:
        with ctx.wrap_socket(raw, server_hostname=name or host) as tls:
            tls.sendall(('GET %s HTTP/1.0\r\nHost: %s\r\nConnection: close\r\n\r\n' % (path, name or host)).encode())
            head = b''
            while b'\r\n' not in head and len(head) < 4096:
                chunk = tls.recv(512)
                if not chunk:
                    break
                head += chunk
    parts = head.split(b' ', 2)
    if len(parts) < 2 or not parts[0].startswith(b'HTTP/') or not parts[1].isdigit():
        raise ValueError('Not an HTTP reply.')
    return int(parts[1])


def _mqtt_connect_packet(client_id):
    cid = client_id.encode()
    payload = struct.pack('!H', len(cid)) + cid
    variable = b'\x00\x04MQTT\x04\x02' + struct.pack('!H', 30)
    remaining = len(variable) + len(payload)
    return b'\x10' + bytes([remaining]) + variable + payload


def mqtt_connack(host, port, certs, service, timeout=10, name=None):
    """MQTT 3.1.1 CONNECT over verified TLS with the service client certificate.

    Returns the CONNACK return code (0 accepted)."""
    certs = pathlib.Path(certs)
    ctx = _client_context(certs / 'broker-ca.crt', certs / (service + '.crt'), certs / (service + '.key'))
    with socket.create_connection((host, port), timeout=timeout) as raw:
        with ctx.wrap_socket(raw, server_hostname=name or host) as tls:
            tls.sendall(_mqtt_connect_packet('hx-activate-' + service))
            data = b''
            while len(data) < 4:
                chunk = tls.recv(4 - len(data))
                if not chunk:
                    raise ValueError('Broker closed the connection without a CONNACK.')
                data += chunk
            if data[0] != 0x20 or data[1] != 2:
                raise ValueError('Unexpected broker reply to CONNECT.')
            return data[3]


def mqtt_refuses_without_certificate(host, port, certs, timeout=10, name=None):
    """True when the broker will not complete an MQTT session without a client certificate."""
    ctx = _client_context(pathlib.Path(certs) / 'broker-ca.crt')
    try:
        with socket.create_connection((host, port), timeout=timeout) as raw:
            with ctx.wrap_socket(raw, server_hostname=name or host) as tls:
                tls.sendall(_mqtt_connect_packet('hx-activate-nocert'))
                data = tls.recv(4)
                return not (len(data) == 4 and data[0] == 0x20 and data[3] == 0)
    except (ssl.SSLError, ConnectionError, socket.timeout, OSError):
        return True


def acl_present(bundle):
    path = pathlib.Path(bundle) / 'acl' / 'acl'
    if path.is_symlink() or not path.is_file():
        raise ValueError('Staged broker ACL is missing.')
    text = path.read_text()
    if not text.startswith('# hexmon broker ACL') or len(text.splitlines()) < 2:
        raise ValueError('Staged broker ACL is empty or not the exported ACL.')
    return True


def api_healthy(port, timeout=3):
    with urllib.request.urlopen('http://127.0.0.1:%d/healthz' % port, timeout=timeout) as response:
        return response.status == 200


def accept_factory(bundle, probes=None, api_port=8000, wait=45):
    """Return the acceptance callback the transaction engine calls.

    The engine adds its own exact image/definition check afterwards. Probes are
    retried for `wait` seconds because freshly started services need time."""
    inputs = STATE.read_private(pathlib.Path(bundle) / 'prepare-inputs.json')
    host, bind, certs = inputs['host'], inputs['bind'], inputs['certs']
    p = probes or {}
    https = p.get('https', https_status)
    connack = p.get('connack', mqtt_connack)
    refuses = p.get('refuses', mqtt_refuses_without_certificate)
    health = p.get('health', api_healthy)

    def check(target):
        if not health(api_port):
            raise ValueError('API health did not answer.')
        if target == 'previous':
            return
        acl_present(bundle)
        # Connect to the bound private address; the certificate must name `host`.
        if https(bind, 8443, certs, '/', name=host) != 200:
            raise ValueError('HTTPS front did not serve the dashboard over the new certificate.')
        if https(bind, 8443, certs, '/v1/me', name=host) not in (401, 403):
            raise ValueError('HTTPS API route did not answer as an authenticated API.')
        for service in ('api', 'ingest'):
            code = connack(bind, 8883, certs, service, name=host)
            if code != 0:
                raise ValueError('Broker refused the %s service certificate (CONNACK %d).' % (service, code))
        if not refuses(bind, 8883, certs, name=host):
            raise ValueError('Broker accepted a connection without a client certificate.')

    def accept(value, target):
        if target not in ('previous', 'candidate'):
            raise ValueError('Unknown acceptance target.')
        until = time.monotonic() + wait
        while True:
            try:
                check(target)
                return None
            except (ValueError, OSError, ssl.SSLError) as error:
                if time.monotonic() >= until:
                    raise ValueError('Runtime acceptance failed: %s' % error)
                time.sleep(1)
    return accept


def activate(root, project, receipt, confirm, probes=None, execute=None, api_port=8000, wait=45):
    root = pathlib.Path(root).resolve()
    receipt = pathlib.Path(receipt).absolute()
    bundle = receipt.parent
    if bundle.is_symlink() or not bundle.is_dir() or bundle.stat().st_mode & 0o077:
        raise ValueError('Prepared plan must stay in a private bundle.')
    text = review_text(bundle)

    def authorize(verb, requested_project, old, new):
        if requested_project != project or verb not in {'activate', 'recover'}:
            raise ValueError('Activation target changed.')
        if confirm(text) is not True:
            raise ValueError('Not confirmed. Nothing was changed.')

    with STATE.Journal(root) as journal:
        effects = TRANSPORT.DockerTransport(root, project, receipt, authorize, accept_factory(bundle, probes, api_port, wait), execute)
        engine = TRANSACTION.Transaction(journal, effects)
        plan = STATE.read_private(receipt)
        images = {name: item['image'] for name, item in plan['current_services'].items()}
        return engine.activate(project, bundle / 'previous-runtime.json', bundle / 'candidate-runtime.json', images, receipt)


def recover(root, project, receipt, confirm, probes=None, execute=None, api_port=8000, wait=45):
    root = pathlib.Path(root).resolve()
    receipt = pathlib.Path(receipt).absolute()
    bundle = receipt.parent
    text = review_text(bundle)

    def authorize(verb, requested_project, old, new):
        if requested_project != project or verb != 'recover':
            raise ValueError('Recovery target changed.')
        if confirm(text) is not True:
            raise ValueError('Not confirmed. Nothing was changed.')

    with STATE.Journal(root) as journal:
        effects = TRANSPORT.DockerTransport(root, project, receipt, authorize, accept_factory(bundle, probes, api_port, wait), execute)
        return TRANSACTION.Transaction(journal, effects).recover()


def tty_confirm(text):
    if not sys.stdin.isatty():
        return False
    print(text)
    return input('Type %s to continue, anything else cancels: ' % CONFIRM_PHRASE).strip() == CONFIRM_PHRASE


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', required=True)
    parser.add_argument('--project', required=True)
    parser.add_argument('--receipt', required=True, help='preflight.json inside the prepared bundle')
    parser.add_argument('--recover', action='store_true')
    args = parser.parse_args()
    try:
        run = recover if args.recover else activate
        result = run(args.root, args.project, args.receipt, tty_confirm)
    except (ValueError, RuntimeError, OSError, KeyError, TypeError, json.JSONDecodeError) as error:
        print(str(error), file=sys.stderr)
        print('If services were touched, the previous runtime was restored or deployment stays blocked. Run with --recover to settle it. Do not delete the plan folder.', file=sys.stderr)
        return 1
    print(json.dumps(result, indent=1))
    print('Secure connection is active. Not proved: source readings, physical meters, background work.')
    return 0


if __name__ == '__main__':
    sys.exit(main())
