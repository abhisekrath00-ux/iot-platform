#!/usr/bin/env python3
"""Tk window for "Secure connection setup". Same flow as the terminal menu entry.

Tk is imported only by main. Nothing is applied without the shown confirmation.
"""
import importlib.util
import pathlib
import queue
import sys
import threading

sys.dont_write_bytecode = True
HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location('secure_connect', HERE / 'secure-connect.py')
core = importlib.util.module_from_spec(spec)
spec.loader.exec_module(core)

LIMIT_TEXT = ('Limit: ' + core.NO_FENCE + '\nThe firewall is not changed. You open ports 8443 and 8883 for your edge PC yourself if needed.')
CHOICES = [('1', 'Use the existing time (I confirm it is correct)'),
           ('2', 'Use an NTP server I enter'),
           ('3', 'Make this server the clock for the site (needs chrony)')]


class Window:
    def __init__(self, root, tk, ttk, messagebox, flow):
        self.root, self.tk, self.ttk, self.box, self.flow = root, tk, ttk, messagebox, flow
        self.events = queue.Queue()
        self.running = False
        root.title('HexThings: Secure connection setup')
        root.geometry('760x720')
        f = ttk.Frame(root, padding=12); f.pack(fill='both', expand=True)
        self.state = tk.StringVar(value='Secure connection: ' + core.tls_state(flow.root))
        ttk.Label(f, textvariable=self.state, font=('TkDefaultFont', 12, 'bold')).pack(anchor='w')
        ttk.Label(f, text=LIMIT_TEXT, wraplength=720, foreground='#8a4b00').pack(anchor='w', pady=(4, 10))
        # step 0
        s0 = ttk.LabelFrame(f, text='Step 0: Time (certificates depend on the clock)', padding=8); s0.pack(fill='x')
        st = flow.time_status()
        sync = {True: 'yes', False: 'NO', None: 'unknown'}[st['synchronized']]
        self.clock = tk.StringVar(value='Server clock: %s   zone: %s   synchronized: %s' % (st['now_utc'], st['timezone'], sync))
        ttk.Label(s0, textvariable=self.clock).pack(anchor='w')
        self.choice = tk.StringVar(value='1')
        for value, text in CHOICES:
            ttk.Radiobutton(s0, text=text, value=value, variable=self.choice, command=self.show_plan).pack(anchor='w')
        row = ttk.Frame(s0); row.pack(fill='x', pady=2)
        ttk.Label(row, text='NTP server / site network:').pack(side='left')
        self.arg = tk.StringVar(); self.arg_entry = ttk.Entry(row, textvariable=self.arg, width=34); self.arg_entry.pack(side='left', padx=6)
        self.confirm_time = tk.BooleanVar(value=False)
        self.confirm_check = ttk.Checkbutton(s0, text='I confirm the time shown above is correct', variable=self.confirm_time)
        self.confirm_check.pack(anchor='w')
        self.plan = tk.Text(s0, height=8, wrap='word', state='disabled'); self.plan.pack(fill='x', pady=4)
        # step 1
        s1 = ttk.LabelFrame(f, text='Step 1: Secure server address', padding=8); s1.pack(fill='x', pady=8)
        self.address = tk.StringVar(value=core.detect_ip())
        ttk.Label(s1, text='This server\'s private IPv4 address:').pack(side='left')
        self.address_entry = ttk.Entry(s1, textvariable=self.address, width=20); self.address_entry.pack(side='left', padx=6)
        # actions
        self.button = ttk.Button(f, text='Create certificates, prepare and activate', command=self.go); self.button.pack(anchor='w', pady=4)
        self.status = tk.StringVar(value='Nothing has been changed.')
        ttk.Label(f, textvariable=self.status, wraplength=720).pack(anchor='w', pady=4)
        self.output = tk.Text(f, height=10, wrap='word', state='disabled'); self.output.pack(fill='both', expand=True)
        self.show_plan()
        self.poll_id = root.after(100, self.poll)
        root.protocol('WM_DELETE_WINDOW', self.close)

    def write(self, widget, text):
        widget.configure(state='normal'); widget.delete('1.0', 'end'); widget.insert('1.0', text); widget.configure(state='disabled')

    def show_plan(self):
        c = self.choice.get()
        try:
            if c == '1':
                text = 'Uses the current clock. Certificates are created only after you tick the confirmation.'
            elif c == '2':
                p = core.TIME.plan_ntp(self.arg.get().strip() or 'ntp.example.org')
                text = 'Run these yourself (sudo shown first):\n' + '\n'.join(p['commands'])
            else:
                p = core.TIME.plan_server_clock(self.arg.get().strip() or '192.168.1.0/24', self.flow.time_status()['chrony_installed'])
                text = p['message'] if p.get('blocked') else 'Run these yourself (sudo shown first):\n' + '\n'.join(p['commands'])
        except ValueError as e:
            text = str(e)
        self.write(self.plan, text)

    def go(self):
        if self.running:
            return
        c = self.choice.get()
        try:
            address = self.flow.set_address(self.address.get())
            if c in ('2', '3'):
                p = core.TIME.plan_ntp(self.arg.get().strip()) if c == '2' else core.TIME.plan_server_clock(self.arg.get().strip(), self.flow.time_status()['chrony_installed'])
                if p.get('blocked'):
                    self.status.set('Chrony is missing. Follow the steps shown, then try again. Nothing changed.'); return
                if not self.box.askokcancel('Time commands', 'Did you run the shown commands successfully?\nThis tool does not run sudo for you.', parent=self.root):
                    self.status.set('Cancelled. Nothing changed.'); return
            ok, why = self.flow.time_gate(self.confirm_time.get() if c == '1' else False) if c == '1' else (self.flow.time_status()['synchronized'] is True, 'The clock is still not synchronized. Check the time commands, or choose option 1 and confirm the shown time.')
            if not ok:
                self.status.set(why); return
        except (ValueError, OSError) as e:
            self.status.set(str(e)); return
        self.running = True
        self.button.state(['disabled'])
        self.status.set('Working on %s. Do not close this window.' % address)

        def confirm(text):
            done = threading.Event(); answer = []
            self.events.put(('ask', text, answer, done)); done.wait()
            return bool(answer and answer[0])

        def work():
            try:
                self.flow.create_certificates(confirmed_time=True)  # gate already passed above
                self.events.put(('log', 'Certificates created: %s' % self.flow.certs))
                self.flow.prepare()
                self.events.put(('log', 'Prepared and checked. Nothing activated yet.'))
                self.flow.activate(confirm)
                self.events.put(('done', 'Secure connection is active. Not proved: source readings, physical meters.'))
            except Exception as e:
                self.events.put(('fail', str(e)[:600]))
        threading.Thread(target=work, daemon=True).start()

    def poll(self):
        try:
            while True:
                ev = self.events.get_nowait()
                if ev[0] == 'ask':
                    _, text, answer, done = ev
                    answer.append(self.box.askokcancel('Activate secure connection', text, parent=self.root)); done.set()
                elif ev[0] == 'log':
                    self.write(self.output, (self.output.get('1.0', 'end').strip() + '\n' + ev[1]).strip())
                else:
                    self.running = False; self.button.state(['!disabled'])
                    self.status.set(ev[1] if ev[0] == 'done' else 'Stopped: ' + ev[1] + '\nIf services were touched the previous setup was restored or deployment stays blocked; use Recover.')
                    self.state.set('Secure connection: ' + core.tls_state(self.flow.root))
        except queue.Empty:
            pass
        self.poll_id = self.root.after(100, self.poll)

    def close(self):
        if self.running:
            self.box.showwarning('In progress', 'Wait for the current step to finish.', parent=self.root); return
        self.root.after_cancel(self.poll_id); self.root.destroy()


def main():
    try:
        import tkinter as tk
        from tkinter import ttk, messagebox
        root = tk.Tk()
    except Exception:
        print('A local graphical desktop and Python Tk are required. Use the terminal entry instead. Nothing changed.', file=sys.stderr)
        return 1
    Window(root, tk, ttk, messagebox, core.Flow(HERE.parent)); root.mainloop(); return 0


if __name__ == '__main__':
    sys.exit(main())
