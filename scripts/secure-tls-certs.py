#!/usr/bin/env python3
"""Generate a NEW private certificate set for the private TLS preparation path.

Offline, OpenSSL only. Creates the exact files `secure-setup.py` requires:
device-ca, broker-ca, broker, https-ca, https, api and ingest. It never reads,
overwrites, rotates or deletes an existing directory, key or certificate, and it
never prints key material. The result is validated with the same checks the
preparation step uses before it is declared complete; on any failure the new
directory is left in place for review and is never reused.

Trust note: the HTTPS and broker CAs created here are new. The edge PC must be
given `https-ca.crt` and `broker-ca.crt` (public files) through the secure
pairing flow; nothing here installs trust anywhere.
"""
import argparse, importlib.util, ipaddress, os, pathlib, re, shutil, subprocess, sys, tempfile
sys.dont_write_bytecode = True
HERE = pathlib.Path(__file__).resolve().parent
_spec = importlib.util.spec_from_file_location('secure_setup', HERE / 'secure-setup.py')
setup = importlib.util.module_from_spec(_spec); _spec.loader.exec_module(setup)

CA_DAYS = 3650
LEAF_DAYS = 825


def openssl(*args):
    p = subprocess.run(['openssl', *map(str, args)], capture_output=True)
    if p.returncode:
        raise ValueError('OpenSSL step failed (' + str(args[0]) + '); nothing was reused or overwritten.')
    return p.stdout


def san_for(host):
    try:
        ipaddress.ip_address(host); return 'IP:' + host
    except ValueError:
        return 'DNS:' + host


def make_ca(out, stem, cn):
    openssl('req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256', '-nodes',
            '-keyout', out / (stem + '.key'), '-out', out / (stem + '.crt'), '-days', CA_DAYS,
            '-subj', '/CN=' + cn, '-addext', 'basicConstraints=critical,CA:TRUE',
            '-addext', 'keyUsage=critical,keyCertSign,cRLSign')


def make_leaf(out, work, stem, issuer, purpose, sans):
    csr = work / (stem + '.csr')
    openssl('req', '-new', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256', '-nodes',
            '-keyout', out / (stem + '.key'), '-out', csr, '-subj', '/CN=' + stem)
    ext = work / (stem + '.ext')
    ext.write_text('basicConstraints=CA:FALSE\nkeyUsage=digitalSignature\nextendedKeyUsage=' + purpose + '\n'
                   + ('subjectAltName=' + ','.join(sans) + '\n' if sans else ''))
    openssl('x509', '-req', '-in', csr, '-CA', out / (issuer + '.crt'), '-CAkey', out / (issuer + '.key'),
            '-CAcreateserial', '-CAserial', work / (issuer + '.srl'), '-out', out / (stem + '.crt'),
            '-days', LEAF_DAYS, '-extfile', ext)


def generate(out, host, gid):
    out = pathlib.Path(out).absolute()
    if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9.-]{0,252}', host):
        raise ValueError('Use a confirmed hostname or IPv4 address only.')
    if not 1 <= gid <= 2147483647:
        raise ValueError('A non-root shared host group ID is required.')
    if out.exists() or out.is_symlink():
        raise ValueError('Output already exists. This tool never overwrites or reuses a certificate directory.')
    if not out.parent.is_dir():
        raise ValueError('Output parent directory must already exist.')
    out.mkdir(mode=0o700)
    work = pathlib.Path(tempfile.mkdtemp(prefix='.tlswork-', dir=out.parent))
    try:
        make_ca(out, 'device-ca', 'HexThings Device CA')
        make_ca(out, 'broker-ca', 'HexThings Broker CA')
        make_ca(out, 'https-ca', 'HexThings HTTPS CA')
        make_leaf(out, work, 'broker', 'broker-ca', 'serverAuth', ['DNS:mosquitto', san_for(host)])
        make_leaf(out, work, 'https', 'https-ca', 'serverAuth', [san_for(host)])
        make_leaf(out, work, 'api', 'device-ca', 'clientAuth', [])
        make_leaf(out, work, 'ingest', 'device-ca', 'clientAuth', [])
        # Group-readable only; the shared group is what the containers run as.
        os.chown(out, -1, gid); os.chmod(out, 0o750)
        for p in out.iterdir():
            os.chown(p, -1, gid); os.chmod(p, 0o640 if p.suffix == '.crt' else 0o640)
        # The Go API loads its device CA, broker and https material by the SAME files:
        # validate with the exact checks the preparation step applies.
        names = ('mosquitto', host)
        setup.check_certificate(out, 'broker', 'broker-ca.crt', 'sslserver', names)
        setup.check_certificate(out, 'https', 'https-ca.crt', 'sslserver', (host,))
        for service in ['api', 'ingest']:
            setup.check_certificate(out, service, 'device-ca.crt', 'sslclient')
        setup.check_issuing_ca(out)
    finally:
        shutil.rmtree(work, ignore_errors=True)
    return out


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--output', required=True); p.add_argument('--host', required=True)
    p.add_argument('--shared-gid', required=True, type=int)
    a = p.parse_args()
    try:
        out = generate(a.output, a.host, a.shared_gid)
    except (ValueError, OSError, subprocess.SubprocessError) as e:
        print(str(e), file=sys.stderr); return 1
    print('New certificate set created and validated at ' + str(out) + '. Private keys are inside: do not share this directory.')
    print('Public files for the edge PC: broker-ca.crt and https-ca.crt. Nothing was installed or activated.')
    return 0


if __name__ == '__main__':
    sys.exit(main())
