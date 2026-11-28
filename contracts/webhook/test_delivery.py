"""Exercise a disposable account with a callback URL reachable from its backend."""
import hashlib
import hmac
import json
import os
import queue
import threading
import unittest
import uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from contracts.public.test_sms import request


class Delivery(unittest.TestCase):
    def test_ownership_and_lost_ack(self):
        token = ""
        attempts = queue.Queue()
        acknowledged = threading.Event()

        class Receiver(BaseHTTPRequestHandler):
            def do_GET(self):
                self.send_response(200)
                self.end_headers()
                self.wfile.write(token.encode())

            def do_POST(self):
                raw = self.rfile.read(int(self.headers["Content-Length"]))
                attempts.put((self.headers, raw))
                if acknowledged.is_set():
                    self.send_response(204)
                    self.end_headers()
                else:
                    acknowledged.set()
                    self.close_connection = True

            def log_message(self, *args):
                pass

        server = ThreadingHTTPServer(("0.0.0.0", int(os.environ["CONTRACT_CALLBACK_PORT"])), Receiver)
        self.addCleanup(server.server_close)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.shutdown)
        url = os.environ["CONTRACT_CALLBACK_URL"]
        cookie = os.environ["CONTRACT_SESSION_COOKIE"]

        def panel(method, path, payload=None, expected=200):
            status, body = request(method, path, payload, cookie=cookie)
            self.assertEqual(status, expected, body)
            return body

        credentials = panel("POST", "/webhooks/credentials", {"url": url})
        self.assertIs(panel("POST", "/webhooks/verify", {"url": url})["verified"], False)
        token = credentials["token"]
        self.assertIs(panel("POST", "/webhooks/verify", {"url": url})["verified"], True)
        hook = panel("POST", "/webhooks", {"url": url, "events": ["sms:created"]}, 201)
        self.addCleanup(panel, "DELETE", "/webhooks/" + hook["id"], None, 204)
        status, sms = request("POST", "/sms/send", {"message": str(uuid.uuid4()),
                              "correspondent_phone_number": "+12025550100"})
        self.assertEqual(status, 201, sms)
        self.addCleanup(request, "DELETE", "/sms/" + sms["id"])
        deliveries = []
        for _ in range(2):
            headers, body = attempts.get(timeout=30)
            self.assertEqual(headers["X-Webhook-Id"], hook["id"])
            stamp = headers["X-Webhook-Timestamp"].encode("ascii")
            digest = hmac.new(credentials["secret"].encode(), stamp + b"." + body, hashlib.sha256)
            self.assertEqual(headers["X-Webhook-Signature"], "sha256=" + digest.hexdigest())
            events = [event for group in json.loads(body)["entities"] if group["entity_id"] == sms["id"]
                      for event in group["events"] if event["event"] == "sms:created"]
            self.assertEqual(len(events), 1)
            self.assertNotIn("message", events[0]["payload"])
            self.assertNotIn("correspondent_phone_number", events[0]["payload"])
            deliveries.append(uuid.UUID(events[0]["delivery_id"]))
        self.assertEqual(deliveries[0], deliveries[1])
