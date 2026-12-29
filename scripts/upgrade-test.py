#!/usr/bin/env python3
"""Upgrades a published version with data to a newer image, as an operator would.

    python3 scripts/upgrade-test.py OLD_VERSION NEW_VERSION

Uses the Compose file for Coolify and a proxy container, because that file opens no port.
"""
import datetime as dt
import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.request

PROJECT, BASE = "upgrade", "http://localhost:18091"
FILE = os.path.join(os.path.dirname(__file__), "..", "deploy", "compose.coolify.yaml")


def compose(version, *args, stdin=None):
    env = {**os.environ, "FLEET_VERSION": version, "SERVICE_URL_FLEET": BASE}
    return subprocess.run(["docker", "compose", "-p", PROJECT, "-f", FILE, *args], env=env, input=stdin, text=True, check=True, capture_output=True).stdout


def call(method, path, token=None, body=None):
    request = urllib.request.Request(BASE + path, method=method, data=None if body is None else json.dumps(body).encode())
    request.add_header("Content-Type", "application/json")
    if token:
        request.add_header("Authorization", "Bearer " + token)
    try:
        with urllib.request.urlopen(request, timeout=15) as response:
            return json.loads(response.read() or b"null")
    except urllib.error.HTTPError as error:
        raise SystemExit(f"{method} {path}: {error.code} {error.read().decode()}")


def login():
    return call("POST", "/api/collections/users/auth-with-password", body={"identity": "old@example.test", "password": "an old password"})["token"]


def wait(what, check, seconds=60):
    end = time.time() + seconds
    while time.time() < end:
        result = check()
        if result:
            return result
        time.sleep(1)
    raise SystemExit("timeout: " + what)


def main(old, new):
    try:
        print("-", old, "with an account, a paired agent and a trip")
        compose(old, "up", "-d", "--wait", "--wait-timeout", "120")
        subprocess.run(["docker", "run", "-d", "--name", "upgrade-proxy", "--network", PROJECT + "_default", "-p", "18091:80", "caddy:2-alpine",
                        "caddy", "reverse-proxy", "--from", ":80", "--to", "fleet:8090"], check=True, capture_output=True)
        compose(old, "exec", "-T", "fleet", "/app/server", "create-user", "old@example.test", "Old", stdin="an old password\n")
        time.sleep(2)
        token = login()
        company = call("POST", "/api/fleet/v1/companies", token, {"name": "Old Lines"})["id"]
        code = call("POST", "/api/fleet/v1/pairing/codes", token, {"company": company})["code"]
        agent = call("POST", "/api/fleet/v1/agents/pair", body={"code": code, "name": "PC", "platform": "test", "version": "0.1.0"})["token"]
        now = dt.datetime.now(dt.timezone.utc)
        iso = lambda t: t.isoformat().replace("+00:00", "Z")
        details = {} if old == "0.1.0" else {"engineDamage": 0.02, "wheels": [{"f": 2, "r": side, "tire": 80, "brake": 150, "damage": 0.25} for side in (-1, 1)]}
        batch = {"schemaVersion": 2 if details else 1, "batchId": "batch-0001", "agentSessionId": "session-0001", "sessionOrdinal": 1, "sentAt": iso(now), "sessionEnded": True,
                 "samples": [{"sequence": i + 1, "capturedAt": iso(now - dt.timedelta(seconds=149 - i)), "source": "native_udp", "isDriving": True,
                              "speedKmh": 72.0, "position": {"x": 20.0 * i, "y": 5.0, "z": 0.0}, **details} for i in range(150)]}
        call("POST", "/api/fleet/v1/agents/telemetry", agent, batch)
        trips = lambda t: call("GET", "/api/collections/trips/records", t)["items"]
        before = wait("trip", lambda: trips(token))[0]
        call("PATCH", f"/api/fleet/v1/trips/{before['id']}", token, {"earnings": 700})

        print("- upgrade to", new)
        compose(new, "up", "-d", "--wait", "--wait-timeout", "120")
        time.sleep(2)
        config = call("GET", "/api/fleet/v1/config")
        assert config["version"] == new and config["setupNeeded"], config
        assert call("GET", "/api/collections/companies/records", token)["totalItems"] == 1, "the old sign-in ended"
        token = login()
        roads = wait("driven roads", lambda: call("GET", f"/api/fleet/v1/map/driven?company={company}", token)["lines"])
        after = trips(token)
        assert len(after) == 1 and after[0]["id"] == before["id"] and after[0]["distanceM"] == before["distanceM"] and after[0]["earnings"] == 700, after
        if [int(n) for n in new.split("-")[0].split(".")] >= [0, 6, 0]:  # drives from before the update teach how long a way takes
            pair = {"company": company, "pairs": [[200, 5, 2200, 5]]}
            known = wait("travel time", lambda: next((d["seconds"] for d in call("POST", "/api/fleet/v1/routes/distances", token, pair)["distances"] if d.get("seconds")), None), 90)
            assert 90 < known < 110, known
        if details:  # the new version finds tyre wear in the samples of the old one
            trip = wait("condition", lambda: next((x for x in trips(token) if x.get("condition")), None))
            assert trip["condition"]["wheels"][0]["end"] == 0.25, trip
            track = call("GET", f"/api/fleet/v1/trips/{trip['id']}/track", token)["points"]
            assert len(track[0]["metrics"]["wheels"]) == 2, track[0]
        call("POST", "/api/fleet/v1/agents/heartbeat", agent, {"sentAt": iso(dt.datetime.now(dt.timezone.utc)), "version": "0.1.0", "platform": "test", "gameState": "no_data",
             "detectedFormat": "", "lastPacketAt": None, "packetsReceived": 0, "packetsInvalid": 0, "queuedSamples": 0, "droppedSamples": 0, "uploadLatencyMs": None,
             "listenAddress": "", "demoMode": False, "capabilities": []})
        assert "/setup#" in compose(new, "logs", "fleet"), "no setup link in the log"
        print(f"- account, organization, trip and income are kept; the old agent still works; {len(roads) // 4} pieces of road were drawn")
    finally:
        subprocess.run(["docker", "rm", "-f", "upgrade-proxy"], capture_output=True)
        compose(new, "down", "-v")


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
