#!/usr/bin/env python3
"""Actual Tk event-loop contracts for the Secure connection window. No Docker, no installs.
Local acceptance (needs Tk and a display, e.g. xvfb-run -a python3 scripts/test-secure-connect-gui-tk.py --require-display).
Skips without them unless --require-display is given."""
import importlib.util, pathlib, sys, time, unittest
REQUIRE = '--require-display' in sys.argv
if REQUIRE: sys.argv.remove('--require-display')
sys.dont_write_bytecode = True
HERE = pathlib.Path(__file__).resolve().parent
s = importlib.util.spec_from_file_location('g', HERE / 'secure-connect-gui.py'); g = importlib.util.module_from_spec(s); s.loader.exec_module(g)
try:
    import tkinter as tk
    from tkinter import ttk
except ImportError:
    tk = None


class Boxes:
    def __init__(self, ok=True): self.ok, self.asked, self.warned = ok, [], 0
    def askokcancel(self, title, text, **k): self.asked.append((title, text)); return self.ok
    def showwarning(self, *a, **k): self.warned += 1


class FakeFlow:
    def __init__(self, fail=None, synced=False):
        self.root = pathlib.Path('/nonexistent'); self.fail, self.synced, self.calls = fail, synced, []; self.certs = '/c'
    def time_status(self): return {'now_utc': 'T', 'timezone': 'UTC', 'synchronized': self.synced, 'chrony_installed': False}
    def time_gate(self, confirmed): return (True, '') if (confirmed or self.synced) else (False, 'The clock is not confirmed.')
    def set_address(self, a): self.calls.append(('addr', a)); return g.core.validate_address(a)
    def create_certificates(self, confirmed_time=False): self.calls.append('certs')
    def prepare(self): self.calls.append('prepare')
    def activate(self, confirm):
        self.calls.append('activate')
        if self.fail: raise RuntimeError(self.fail)
        if not confirm('review text'): raise ValueError('Not confirmed. Nothing was changed.')


@unittest.skipIf(tk is None and not REQUIRE, 'Tk unavailable')
class Tests(unittest.TestCase):
    def make(self, flow, ok=True):
        try: root = tk.Tk()
        except tk.TclError:
            if REQUIRE: raise
            self.skipTest('no display')
        boxes = Boxes(ok); w = g.Window(root, tk, ttk, boxes, flow); self.addCleanup(lambda: root.destroy() if root.winfo_exists() else None)
        return root, w, boxes

    def wait(self, root, w, seconds=5):
        end = time.time() + seconds
        while time.time() < end and w.running: root.update(); time.sleep(0.02)
        for _ in range(5): root.update(); time.sleep(0.02)

    def test_refuses_until_time_confirmed_and_changes_nothing(self):
        f = FakeFlow(); root, w, b = self.make(f); w.address.set('192.168.1.20'); w.go(); self.wait(root, w)
        self.assertEqual([c for c in f.calls if c != ('addr', '192.168.1.20')], [])
        self.assertIn('not confirmed', w.status.get())

    def test_bad_address_refused(self):
        f = FakeFlow(); root, w, b = self.make(f); w.address.set('8.8.8.8'); w.confirm_time.set(True); w.go(); self.wait(root, w)
        self.assertEqual([c for c in f.calls if c in ('certs','prepare','activate')], []); self.assertIn('private', w.status.get())

    def test_happy_path_asks_before_activation(self):
        f = FakeFlow(); root, w, b = self.make(f); w.address.set('192.168.1.20'); w.confirm_time.set(True); w.go(); self.wait(root, w)
        self.assertEqual(f.calls[1:], ['certs', 'prepare', 'activate']); self.assertEqual(len(b.asked), 1)
        self.assertIn('active', w.status.get()); self.assertFalse(w.running)

    def test_declined_confirmation_stops(self):
        f = FakeFlow(); root, w, b = self.make(f, ok=False); w.address.set('192.168.1.20'); w.confirm_time.set(True); w.go(); self.wait(root, w)
        self.assertIn('Stopped', w.status.get()); self.assertIn('Nothing was changed', w.status.get())

    def test_failure_is_shown_and_button_returns(self):
        f = FakeFlow(fail='boom'); root, w, b = self.make(f); w.address.set('192.168.1.20'); w.confirm_time.set(True); w.go(); self.wait(root, w)
        self.assertIn('boom', w.status.get()); self.assertIn('restored', w.status.get())
        self.assertNotIn('disabled', w.button.state())

    def test_limit_text_visible_and_close_blocked_while_running(self):
        root, w, b = self.make(FakeFlow()); self.assertIn('No database-level writer fence', g.LIMIT_TEXT)
        w.running = True; w.close(); self.assertEqual(b.warned, 1); w.running = False


if __name__ == '__main__':
    unittest.main()
