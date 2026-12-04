#!/usr/bin/env python3
"""TLS activation script tests: real local TLS handshakes, no Docker, no owner changes."""
import http.server
import importlib.util
import json
import os
import pathlib
import socketserver
import ssl
import subprocess
import sys
import tempfile
import threading
import unittest

HERE = pathlib.Path(__file__).resolve().parent
sys.dont_write_bytecode = True


def load(name):
    spec = importlib.util.spec_from_file_location(name.replace('-', '_'), HERE / (name + '.py'))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


act = load('secure-tls-activate')


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        code = 200 if self.path == '/' else 401
        self.send_response(code); self.send_header('Content-Length', '0'); self.end_headers()

    def log_message(self, *a):
        pass


class Mqtt(socketserver.BaseRequestHandler):
    def handle(self):
        try:
            self.request.recv(64)
            self.request.sendall(b'\x20\x02\x00\x00')
        except OSError:
            pass


def serve(handler_class, cert, key, ca=None, require_client=False, http_mode=False):
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.load_cert_chain(str(cert), str(key))
    if require_client:
        ctx.verify_mode = ssl.CERT_REQUIRED
        ctx.load_verify_locations(cafile=str(ca))
    server = (http.server.HTTPServer if http_mode else socketserver.TCPServer)(('127.0.0.1', 0), handler_class)
    server.socket = ctx.wrap_socket(server.socket, server_side=True)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server


class Tests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        cls.certs = pathlib.Path(cls.tmp.name) / 'certs'
        subprocess.run([sys.executable, str(HERE / 'secure-tls-certs.py'), '--output', str(cls.certs), '--host', '127.0.0.1', '--shared-gid', str(os.getgid())], check=True, capture_output=True)

    @classmethod
    def tearDownClass(cls):
        cls.tmp.cleanup()

    def test_https_verified_against_new_ca(self):
        c = self.certs
        s = serve(Handler, c / 'https.crt', c / 'https.key', http_mode=True)
        try:
            port = s.server_address[1]
            self.assertEqual(act.https_status('127.0.0.1', port, c, '/'), 200)
            self.assertEqual(act.https_status('127.0.0.1', port, c, '/v1/x'), 401)
            # the broker CA is the wrong trust root for HTTPS and must fail
            other = pathlib.Path(self.tmp.name) / 'wrong'; other.mkdir(exist_ok=True)
            (other / 'https-ca.crt').write_bytes((c / 'broker-ca.crt').read_bytes())
            with self.assertRaises(Exception):
                act.https_status('127.0.0.1', port, other, '/')
        finally:
            s.shutdown()

    def test_mqtt_client_certificate_required_and_accepted(self):
        c = self.certs
        s = serve(Mqtt, c / 'broker.crt', c / 'broker.key', ca=c / 'device-ca.crt', require_client=True)
        try:
            port = s.server_address[1]
            self.assertEqual(act.mqtt_connack('127.0.0.1', port, c, 'api'), 0)
            self.assertTrue(act.mqtt_refuses_without_certificate('127.0.0.1', port, c))
        finally:
            s.shutdown()

    def test_open_broker_without_client_cert_is_rejected_by_acceptance(self):
        c = self.certs
        s = serve(Mqtt, c / 'broker.crt', c / 'broker.key')
        try:
            self.assertFalse(act.mqtt_refuses_without_certificate('127.0.0.1', s.server_address[1], c))
        finally:
            s.shutdown()

    def test_connects_to_address_but_verifies_certificate_name(self):
        named = pathlib.Path(self.tmp.name) / 'named'
        subprocess.run([sys.executable, str(HERE / 'secure-tls-certs.py'), '--output', str(named), '--host', 'hexthings.test', '--shared-gid', str(os.getgid())], check=True, capture_output=True)
        s = serve(Handler, named / 'https.crt', named / 'https.key', http_mode=True)
        try:
            port = s.server_address[1]
            self.assertEqual(act.https_status('127.0.0.1', port, named, '/', name='hexthings.test'), 200)
            with self.assertRaises(ssl.SSLError):
                act.https_status('127.0.0.1', port, named, '/')
        finally:
            s.shutdown()

    def bundle(self, acl_text):
        b = pathlib.Path(tempfile.mkdtemp(dir=self.tmp.name)); b.chmod(0o700)
        (b / 'acl').mkdir()
        if acl_text is not None:
            (b / 'acl' / 'acl').write_text(acl_text)
        f = b / 'prepare-inputs.json'
        f.write_text(json.dumps({'bind': '127.0.0.1', 'host': '127.0.0.1', 'certs': str(self.certs)}))
        f.chmod(0o600)
        return b

    def test_acceptance_sequence_and_each_failure_blocks(self):
        b = self.bundle('# hexmon broker ACL\nuser api\n')
        good = {'https': lambda h, p, c, path, **k: 200 if path == '/' else 401,
                'connack': lambda *a, **k: 0, 'refuses': lambda *a, **k: True, 'health': lambda port: True}
        act.accept_factory(b, good, wait=0)({}, 'candidate')
        self.assertIsNone(act.accept_factory(b, good, wait=0)({}, 'previous'))
        for name, bad in [('https', lambda h, p, c, path, **k: 500), ('connack', lambda *a, **k: 5), ('refuses', lambda *a, **k: False), ('health', lambda port: False)]:
            with self.assertRaises(ValueError, msg=name):
                act.accept_factory(b, dict(good, **{name: bad}), wait=0)({}, 'candidate')

    def test_missing_or_empty_acl_blocks(self):
        for text in (None, '', '# hexmon broker ACL\n'):
            b = self.bundle(text)
            with self.assertRaises(ValueError):
                act.acl_present(b)

    def test_review_text_states_limits_and_address(self):
        text = act.review_text(self.bundle('# hexmon broker ACL\nx\n'))
        self.assertIn('No database-level writer fence', text)
        self.assertIn('127.0.0.1', text)
        self.assertIn('firewall', text)

    def test_unconfirmed_does_not_proceed(self):
        b = self.bundle('# hexmon broker ACL\nx\n')
        with self.assertRaises((ValueError, KeyError, OSError)):
            act.activate(b.parent, 'fixture', b / 'preflight.json', lambda t: False)


if __name__ == '__main__':
    unittest.main()
