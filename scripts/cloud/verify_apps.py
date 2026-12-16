"""Exercise real HTTPS endpoints without logging credentials or invoking a model."""
import argparse
import base64
import datetime
import http.cookiejar
import json
from pathlib import Path
import time
import uuid
from urllib.error import HTTPError
from urllib.request import HTTPCookieProcessor, Request, build_opener

ROOT = Path(__file__).resolve().parents[2]
LOCAL = ROOT / '.local/cloud'


class Viewer:
    def __init__(self, base):
        self.base = base.rstrip('/')
        self.jar = http.cookiejar.CookieJar()
        self.opener = build_opener(HTTPCookieProcessor(self.jar))
        self.call('/', expected=401)
        access = json.loads((LOCAL / 'access.json').read_text())
        basic = base64.b64encode((access['username'] + ':' + access['password']).encode()).decode()
        self.call('/', headers={'Authorization': 'Basic ' + basic})
        assert any(c.name == 'forge_demo_session' for c in self.jar), 'Viewer login did not establish a cookie'

    def call(self, path, data=None, method=None, headers=None, expected=200):
        h = {'Content-Type': 'application/json'}
        h.update(headers or {})
        verb = method or ('POST' if data is not None else 'GET')
        if verb not in ('GET', 'HEAD', 'OPTIONS'):
            h.setdefault('Origin', self.base)
        req = Request(self.base + path, method=verb, headers=h,
                      data=json.dumps(data).encode() if data is not None else None)
        try:
            response = self.opener.open(req, timeout=40)
        except HTTPError as error:
            response = error
        with response:
            payload = response.read().decode()
            allowed = expected if isinstance(expected, tuple) else (expected,)
            assert response.status in allowed, f'{verb} {path}: expected {expected}, received {response.status}; {payload[:160]}'
            try:
                return json.loads(payload)
            except json.JSONDecodeError:
                return payload


def wait_for(operation, predicate, timeout=180):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        value = operation()
        if predicate(value):
            return value
        time.sleep(3)
    raise RuntimeError('Timed out waiting for actual backend state')


def control(base):
    view = Viewer(base)
    secrets = json.loads((LOCAL / 'app-secrets.json').read_text())
    member = {'Authorization': 'Bearer ' + secrets['alpha-user']}
    admin = {'Authorization': 'Bearer ' + secrets['operator'], 'X-Forge-Tenant': 'alpha'}
    config = view.call('/api/v1/config', headers=member)
    assert config['mode'] == 'kubernetes'
    view.call('/api/v1/requests', expected=401)
    view.call('/api/v1/requests', headers={**member, 'X-Forge-Tenant': 'beta'}, expected=403)
    view.call('/api/v1/requests', {}, headers={**member, 'Origin': 'https://invalid.example'}, expected=403)
    key = 'cloud-smoke-' + uuid.uuid4().hex
    body = {'name': 'cloud-smoke-' + uuid.uuid4().hex[:8], 'kind': 'container',
            'region': 'us-east', 'cpu': 1, 'memoryGiB': 1, 'ttlMinutes': 5}
    request = view.call('/api/v1/requests', body, headers={**member, 'Idempotency-Key': key}, expected=202)
    path = '/api/v1/requests/' + request['id']
    ready = None
    try:
        assert request['state'] == 'PendingApproval'
        replay = view.call('/api/v1/requests', body, headers={**member, 'Idempotency-Key': key})
        assert replay['id'] == request['id']
        view.call('/api/v1/requests', {**body, 'name': 'over-quota'},
                  headers={**member, 'Idempotency-Key': key + '-quota'}, expected=409)
        view.call(path + '/approve', {}, headers=member, expected=403)
        view.call(path + '/approve', {}, headers=admin)
        ready = wait_for(lambda: view.call(path, headers=member), lambda x: x['state'] == 'Ready')
        assert not ready['simulated']
        assert {'Deployment', 'Service'} <= {r['kind'] for r in ready['resources']}
        telemetry = view.call('/api/v1/telemetry', headers=member)
        metrics = view.call('/metrics', headers=member)
        assert 'forge_http_requests_total' in metrics
    finally:
        view.call(path, method='DELETE', headers=member, expected=(200, 202))
        deleted = wait_for(lambda: view.call(path, headers=member), lambda x: x['state'] == 'Deleted')
    return {'passed': True, 'environment': 'AWS EKS / HTTPS', 'mode': config['mode'],
            'checks': ['viewer login', 'bearer authentication', 'tenant boundary', 'cross-origin rejection',
                       'durable request', 'idempotency', 'quota admission', 'administrator approval',
                       'automatic readiness', 'measured metrics', 'resource reclamation'],
            'resources': ready['resources'], 'finalState': deleted['state'], 'telemetry': telemetry}


def agent(base):
    view = Viewer(base)
    cfg = view.call('/api/config')
    sessions = view.call('/api/sessions')
    assert isinstance(sessions, list)
    view.call('/api/sessions', {}, expected=403)
    session = view.call('/api/sessions', {}, headers={'X-Forge-CSRF': cfg['csrf']})
    assert session['id']
    return {'passed': True, 'environment': 'AWS EKS / HTTPS',
            'checks': ['viewer login', 'runtime configuration', 'session listing', 'CSRF rejection', 'session creation'],
            'modelConfigured': cfg['configured'], 'modelInvocationVerified': False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('application', choices=['control', 'agent'])
    args = parser.parse_args()
    sites = json.loads((LOCAL / 'endpoints.json').read_text())
    result = globals()[args.application](sites[args.application])
    result['verifiedAt'] = datetime.datetime.now(datetime.timezone.utc).isoformat()
    dest = LOCAL / (args.application + '-verification.json')
    dest.write_text(json.dumps(result, indent=2) + '\n')
    print('PASS:', args.application, 'cloud backend; sanitized evidence saved locally')


if __name__ == '__main__':
    main()
