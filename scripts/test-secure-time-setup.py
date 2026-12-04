#!/usr/bin/env python3
import importlib.util, pathlib, sys, unittest
sys.dont_write_bytecode = True
p = pathlib.Path(__file__).with_name('secure-time-setup.py')
s = importlib.util.spec_from_file_location('t', p); t = importlib.util.module_from_spec(s); s.loader.exec_module(t)


class R:
    def __init__(self, out, code=0): self.stdout, self.returncode = out, code


class Tests(unittest.TestCase):
    def test_status_parses(self):
        r = t.status(lambda c: R('Timezone=Asia/Kolkata\nNTPSynchronized=yes\n'))
        self.assertIs(r['synchronized'], True); self.assertEqual(r['timezone'], 'Asia/Kolkata')
        self.assertIs(t.status(lambda c: R('NTPSynchronized=no\n'))['synchronized'], False)
        self.assertIsNone(t.status(lambda c: R('', 1))['synchronized'])

    def test_server_validation(self):
        for ok in ['pool.ntp.org', '192.168.1.5', 'ntp1']: self.assertTrue(t.valid_server(ok), ok)
        for bad in ['', 'a b', 'x;rm -rf /', '1.2.3', '300.1.1.1', '$(id)', 'a\nb', None, '-x.com']: self.assertFalse(t.valid_server(bad), bad)

    def test_ntp_plan_shows_sudo_and_content(self):
        p = t.plan_ntp('pool.ntp.org')
        self.assertTrue(p['needs_sudo']); self.assertEqual(p['content'], '[Time]\nNTP=pool.ntp.org\n')
        self.assertTrue(all(c.startswith(('sudo', 'printf', 'timedatectl')) for c in p['commands']))
        with self.assertRaises(ValueError): t.plan_ntp('x;reboot')

    def test_chrony_absent_gives_exact_offline_steps(self):
        p = t.plan_server_clock('192.168.1.0/24', False)
        self.assertTrue(p['blocked']); self.assertIn('chrony', p['message']); self.assertIn('USB', p['message'])
        self.assertNotIn('commands', p)

    def test_chrony_present_and_bad_subnet(self):
        p = t.plan_server_clock('10.0.0.0/8', True)
        self.assertFalse(p['blocked']); self.assertIn('allow 10.0.0.0/8', p['content'])
        for bad in ['10.0.0.0', '10.0.0.0/33', '999.0.0.0/8', 'a/b', '10.0.0.0/8;x']:
            with self.assertRaises(ValueError): t.plan_server_clock(bad, True)

    def test_edge_command_validates(self):
        self.assertIn('/manualpeerlist:"192.168.1.20"', t.edge_time_source_command('192.168.1.20')[0])
        with self.assertRaises(ValueError): t.edge_time_source_command('x" & calc')

    def test_gate(self):
        st = {'synchronized': False, 'now_utc': 'T'}
        self.assertFalse(t.certificates_allowed(st)[0])
        self.assertTrue(t.certificates_allowed(st, True)[0])
        self.assertFalse(t.certificates_allowed(st, 'yes')[0])
        self.assertTrue(t.certificates_allowed({'synchronized': True, 'now_utc': 'T'})[0])


if __name__ == '__main__':
    unittest.main()
