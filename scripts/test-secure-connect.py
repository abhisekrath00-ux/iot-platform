#!/usr/bin/env python3
"""Guided secure connection flow tests: no Docker, no owner changes. Tk window tests run only with a display."""
import importlib.util, json, os, pathlib, sys, tempfile, unittest
sys.dont_write_bytecode = True
HERE = pathlib.Path(__file__).resolve().parent
def load(n, f):
    s = importlib.util.spec_from_file_location(n, HERE / f); m = importlib.util.module_from_spec(s); s.loader.exec_module(m); return m
c = load('sc', 'secure-connect.py')


class R:
    def __init__(self, code=0, out='', err=''): self.returncode, self.stdout, self.stderr = code, out, err


class Tests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(); self.root = pathlib.Path(self.tmp.name)
    def tearDown(self): self.tmp.cleanup()

    def test_address_rules(self):
        self.assertEqual(c.validate_address(' 10.1.2.3 '), '10.1.2.3')
        for bad in ['', '0.0.0.0', '127.0.0.1', '8.8.8.8', '169.254.1.1', '224.0.0.1', 'host.local', '1.2.3', '192.168.1.20; x']:
            with self.assertRaises(ValueError, msg=bad): c.validate_address(bad)

    def test_tls_state(self):
        self.assertEqual(c.tls_state(self.root), 'not active')
        d = self.root / '.secure-deployment'; d.mkdir(mode=0o700)
        self.assertEqual(c.tls_state(self.root), 'not active')
        for phase, sel, want in [('committed', True, 'active'), ('committed', False, 'needs recovery'),
                                 ('restored', False, 'not active'), ('changing', False, 'needs recovery'),
                                 ('rolled_back', False, 'needs recovery')]:
            (d / 'journal.json').write_text(json.dumps({'phase': phase, 'kind': 'transport_only'}))
            sel_file = d / 'selected.json'
            sel_file.write_text('{}') if sel else sel_file.unlink(missing_ok=True)
            self.assertEqual(c.tls_state(self.root), want, phase)
        (d / 'journal.json').write_text('not json'); self.assertEqual(c.tls_state(self.root), 'needs recovery')

    def test_certificates_refused_until_clock_ok(self):
        f = c.Flow(self.root); f.time_status = lambda: {'synchronized': False, 'now_utc': 'T', 'chrony_installed': False}
        f.set_address('192.168.1.20')
        with self.assertRaises(ValueError): f.create_certificates(False)
        self.assertEqual(list(self.root.iterdir()), [])
        f.create_certificates(True)
        self.assertTrue((f.certs / 'broker.crt').is_file())
        f2 = c.Flow(self.root, clock=lambda: 'x'); f2.time_status = lambda: {'synchronized': True, 'now_utc': 'T'}
        f2.set_address('192.168.1.21'); f2.create_certificates(False)

    def test_prepare_needs_certs_and_stops_on_docker_failure(self):
        f = c.Flow(self.root, runner=lambda cmd, **k: R(1))
        f.set_address('192.168.1.20')
        with self.assertRaises(ValueError): f.prepare()
        f.time_status = lambda: {'synchronized': True, 'now_utc': 'T'}; f.create_certificates()
        with self.assertRaises(ValueError): f.prepare()
        self.assertFalse(any(p.name.startswith(('secure-tls-', '.tls-base')) for p in self.root.iterdir()))

    def test_prepare_requires_project_name_and_cleans_base_file(self):
        seen = []
        def run(cmd, **k):
            seen.append(cmd)
            return R(0, json.dumps({'services': {}})) if 'compose' in cmd else R(1, err='x')
        f = c.Flow(self.root, runner=run); f.time_status = lambda: {'synchronized': True, 'now_utc': 'T'}
        f.set_address('192.168.1.20'); f.create_certificates()
        with self.assertRaises(ValueError): f.prepare()
        self.assertFalse(any(p.name.startswith('.tls-base') for p in self.root.iterdir()))

    def test_menu_and_status_wiring(self):
        text = (HERE / 'setup.sh').read_text()
        self.assertIn('secure-connect', text); self.assertIn('Secure connection setup', text)
        self.assertIn('Secure connection (TLS)', text)
        import re
        n = lambda name: len(re.findall(r'"[^"]*"', re.search(name + r'=\((.*)\)', text).group(1)))
        self.assertEqual(n('labels'), n('hints'))
        self.assertEqual(len(re.search(r'keys=\((.*?)\)', text).group(1).split()), n('labels'))


if __name__ == '__main__':
    unittest.main()
