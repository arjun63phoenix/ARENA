"""Loopback controller client for local services."""
import json
import os
import urllib.request


def api(path, data=None):
    req = urllib.request.Request(
        "http://127.0.0.1:7300/" + path,
        None if data is None else json.dumps(data).encode(),
        {"Authorization": "Bearer " + os.environ["LAB_TOKEN"],
         "Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=5) as response:
        return json.load(response)
