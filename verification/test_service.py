"""Trusted synthetic deployment, ephemeral loopback-only PostgreSQL."""
import json
import os
import secrets
import subprocess
import tempfile
import time
import unittest
import uuid
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import build_opener, ProxyHandler, Request

from evaluation.model import Ledger
from evaluation.scenarios import base

ROOT = Path(__file__).resolve().parents[1]
IMAGE = 'postgres@sha256:a0aa83bb6b608d6d3471e79745b6be0fd25f09d1ae6a2ad87bb4b0074816ffbf'


def docker(*args, **kwargs):
    return subprocess.check_output(['docker', *args], text=True, timeout=45, **kwargs).strip()


@contextmanager
def database():
    name = 'order-test-' + uuid.uuid4().hex
    password = secrets.token_hex(24)
    docker('run', '-d', '--rm', '--pull=never', '--name', name,
           '--tmpfs', '/var/lib/postgresql/data', '-p', '127.0.0.1::5432',
           '-e', 'POSTGRES_PASSWORD', IMAGE, env=dict(os.environ, POSTGRES_PASSWORD=password))
    try:
        port = docker('port', name, '5432/tcp').rsplit(':', 1)[1]
        for _ in range(60):
            try:
                docker('exec', name, 'pg_isready', '-h', '127.0.0.1', '-U', 'postgres')
                break
            except subprocess.CalledProcessError:
                time.sleep(.4)
        else:
            raise TimeoutError('database startup')

        def sql(query):
            return docker('exec', name, 'psql', '-XAt', '-v', 'ON_ERROR_STOP=1',
                          '-U', 'postgres', '-c', query)
        yield f'postgres://postgres:{password}@127.0.0.1:{port}/postgres?sslmode=disable', sql
    finally:
        docker('rm', '-f', name)


@contextmanager
def endpoint(service, profile, url):
    with subprocess.Popen([service, profile, '127.0.0.1:0'], env=dict(os.environ, ORDER_DB=url),
                          stdout=subprocess.PIPE, text=True) as proc:
        try:
            address = proc.stdout.readline().strip()
            if not address.startswith('127.0.0.1:'):
                raise RuntimeError('service failed to bind')

            def submit(key, command):
                req = Request(f'http://{address}/v1/commands', data=json.dumps(command).encode(),
                              headers={'Idempotency-Key': key, 'Content-Type': 'application/json'})
                try:
                    with build_opener(ProxyHandler({})).open(req, timeout=40) as response:
                        return json.load(response)
                except HTTPError as exc:
                    exc.close()
                    return exc.code
            yield submit
        finally:
            proc.kill()
            proc.wait(timeout=10)


def build(src, target):
    subprocess.run(['go', 'build', '-o', str(target), '.'], cwd=src, check=True,
                   env=dict(os.environ, GOTOOLCHAIN='go1.25.0'), timeout=180)


class Service(unittest.TestCase):
    def test_recovery_and_exclusion(self):
        with tempfile.TemporaryDirectory() as tmp, database() as (url, sql):
            host = Path(tmp) / 'http.exe'
            profile = Path(tmp) / 'orders.exe'
            build(ROOT / 'application/service', host)
            projects = sorted((ROOT / 'implementations').glob('*/go.mod'))
            self.assertEqual(len(projects), 4)
            for module in projects:
                with self.subTest(profile=module.parent.name):
                    build(module.parent, profile)
                    self.exercise(host, profile, url, sql)

    def exercise(self, host, profile, url, sql):
        # Migrate an earlier journal containing a real account row.
        sql('DROP TABLE IF EXISTS order_requests; CREATE TABLE order_requests ('
            'seq bigint PRIMARY KEY CHECK(seq>0), request_key text UNIQUE NOT NULL, '
            'body bytea NOT NULL, reply bytea NOT NULL)')
        first = base()[0]
        model = Ledger()
        expected = model.observe(first)
        body = json.dumps(first, separators=(',', ':')).encode().hex()
        reply = json.dumps(expected, separators=(',', ':')).encode().hex()
        sql(f"INSERT INTO order_requests VALUES(1,'create',decode('{body}','hex'),"
            f"decode('{reply}','hex'))")
        with endpoint(host, profile, url) as one, endpoint(host, profile, url) as two:
            self.assertEqual(one('create', first), expected)
            for i, cmd in enumerate(base(stock=11)[1:3]):
                self.assertEqual(one(f'setup{i}', cmd), model.observe(cmd))
            self.assertEqual(one('bad key', first), 400)
            self.assertEqual(one('create', dict(Op='report')), 409)
            cmd = base()[-1]
            sql("ALTER TABLE order_requests ADD CONSTRAINT fault CHECK(request_key <> 'fault')")
            self.assertEqual(two('fault', cmd), 503)
            report = dict(Op='report')
            self.assertEqual(two('verify', report), model.observe(report))
            with ThreadPoolExecutor(max_workers=2) as pool:
                jobs = [pool.submit(send, key, dict(cmd, ID=key))
                        for send, key in [(one, 'a'), (two, 'b')]]
                results = [job.result() for job in jobs]
            codes = [row['Code'] for row in results]
            self.assertCountEqual(codes, ['ok', 'shortage'])
            winner = 'ab'[codes.index('ok')]
            model.observe(dict(cmd, ID=winner))
            self.assertEqual(one('check', report), model.observe(report))
            pay = dict(Op='pay', ID=winner)
            paid = model.observe(pay)
            self.assertEqual(two('capture', pay), paid)
            cancel = dict(Op='cancel', ID=winner)
            self.assertEqual(one('undo', cancel), model.observe(cancel))
        with endpoint(host, profile, url) as restarted:
            self.assertEqual(restarted('capture', pay), paid)
            self.assertEqual(restarted('after', report), model.observe(report))
        self.assertEqual(sql('SELECT count(*) FROM order_requests'), '10')
        sql("UPDATE order_requests SET reply='{}' WHERE seq=2")
        with endpoint(host, profile, url) as broken:
            self.assertEqual(broken('setup0', base()[1]), 503)
            self.assertEqual(broken('no_append', report), 503)
        self.assertEqual(sql('SELECT count(*) FROM order_requests'), '10')
