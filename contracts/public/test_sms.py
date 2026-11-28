"""Run against a disposable account with no bound devices."""
import json
import os
import unittest
import uuid
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen


def request(method, path, payload=None, *, anonymous=False, cookie=None):
    headers = {"Content-Type": "application/json"}
    if cookie:
        headers["Cookie"] = cookie
    elif not anonymous:
        headers["X-Api-Key"] = os.environ["CONTRACT_API_KEY"]
    req = Request(os.environ["CONTRACT_API_URL"].rstrip("/") + path, method=method,
                  data=None if payload is None else json.dumps(payload).encode(), headers=headers)
    try:
        response = urlopen(req, timeout=10)
    except HTTPError as error:
        response = error
    with response:
        body = response.read()
        return response.status, json.loads(body) if body else None


class PublicSms(unittest.TestCase):
    def test_anonymous_operations(self):
        catalog = Path(__file__).resolve().parents[1] / "catalog.json"
        scenarios = [case for case in json.loads(catalog.read_text())
                     if case["actor"] == "External" and case["protocol"] == "REST"
                     and case["status"] == 401]
        self.assertTrue(scenarios)
        entity_id = str(uuid.uuid4())
        payloads = {
            "POST /sms/send": {"message": "contract", "correspondent_phone_number": "+12025550100"},
            "PATCH /sms/{sms_id}": {"status": "sent"},
            "PATCH /devices/{device_id}": {"name": "contract"},
            "PATCH /users/me/unbind-strategy": {"strategy": "hold"},
            "PATCH /users/me/hold-degrade-to-reassign": {"enabled": True},
            "PATCH /users/me/device-defaults": {"is_active": True, "queue_capacity": 1, "balancer_weight": 1},
            "PATCH /users/me/balancer-strategy": {"strategy": "round_robin"},
        }
        for scenario in scenarios:
            with self.subTest(id=scenario["id"]):
                method, template = scenario["operation"].split()
                path = template.format(device_id=entity_id, sms_id=entity_id)
                status, body = request(method, path, payloads.get(scenario["operation"]), anonymous=True)
                self.assertEqual(status, 401, body)
                self.assertIsInstance(body, dict)

    def test_send_read_delete(self):
        payload = {"message": str(uuid.uuid4()), "correspondent_phone_number": "+12025550100"}
        status, created = request("POST", "/sms/send", payload)
        self.assertEqual(status, 201, created)
        path = "/sms/" + str(uuid.UUID(created["id"]))
        self.addCleanup(self.delete_sms, path)
        status, sms = request("GET", path)
        self.assertEqual(status, 200, sms)
        for key, value in dict(payload, id=created["id"], direction="outgoing").items():
            self.assertEqual(sms[key], value)
        self.assertIsInstance(sms["status"], str)

    def delete_sms(self, path):
        status, body = request("DELETE", path)
        self.assertEqual(status, 204, body)

    def test_missing_message(self):
        self.assertEqual(request("POST", "/sms/send", {})[0], 400)

    def test_unknown_id(self):
        self.assertEqual(request("GET", "/sms/" + str(uuid.uuid4()))[0], 404)


if __name__ == "__main__":
    unittest.main()
