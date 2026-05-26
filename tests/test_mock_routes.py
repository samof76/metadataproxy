import os

os.environ['MOCK_API'] = 'True'
os.environ['DEFAULT_ROLE'] = 'test-role'
os.environ['DEFAULT_ACCOUNT_ID'] = '123456789012'

from metadataproxy import app  # noqa: E402

import pytest  # noqa: E402


@pytest.fixture
def client():
    app.config['TESTING'] = True
    with app.test_client() as client:
        yield client


def test_root(client):
    resp = client.get('/latest/')
    assert resp.status_code == 200
    assert b'meta-data' in resp.data


def test_instance_id(client):
    resp = client.get('/latest/meta-data/instance-id')
    assert resp.status_code == 200
    assert b'i-mockedid' in resp.data


def test_ami_id(client):
    resp = client.get('/latest/meta-data/ami-id')
    assert resp.status_code == 200
    assert b'ami-mockedami' in resp.data


def test_placement_az(client):
    resp = client.get('/latest/meta-data/placement/availability-zone')
    assert resp.status_code == 200
    assert b'us-east-1a' in resp.data


def test_instance_identity_document(client):
    resp = client.get('/latest/dynamic/instance-identity/document')
    assert resp.status_code == 200
    data = resp.get_json()
    assert data['region'] == 'us-east-1'
    assert data['instanceType'] == 't2.medium'
