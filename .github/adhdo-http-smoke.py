import json
import secrets
import sys
from urllib.error import HTTPError
from urllib.request import Request, urlopen

base = sys.argv[1].rstrip("/")
prefix = secrets.token_hex(4)

def call(path, method="GET", body=None, token=None, wanted=(200,), content_type="application/json"):
    url = base + path
    headers = {}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    if body is not None:
        headers["Content-Type"] = content_type
    request = Request(url, json.dumps(body).encode() if body is not None else None, headers, method=method)
    try:
        response = urlopen(request, timeout=15)
        status, raw = response.status, response.read()
    except HTTPError as error:
        status, raw = error.code, error.read()
    if status not in wanted:
        raise AssertionError(f"{method} {path} returned {status}, expected {wanted}: {raw.decode()}")
    return json.loads(raw) if raw and path != "/" else raw

assert b"<title>ADHdo</title>" in call("/")
call("/api/v1/info")

def account(suffix):
    username = f"smoke_{prefix}_{suffix}"
    password = secrets.token_urlsafe(24)
    call("/api/v2/register", "POST", {"username": username, "email": f"{username}@example.invalid", "password": password}, wanted=(200, 201))
    return username, call("/api/v2/login", "POST", {"username": username, "password": password})["token"]

_, owner = account("owner")
member_name, member = account("member")
home = call("/api/v2/projects", "POST", {"title": "Synthetic household", "area_visibility": "project"}, owner, (201,))["id"]
home_path = f"/api/v2/projects/{home}"
call(f"{home_path}/users", "POST", {"username": member_name, "permission": 1}, owner, (201,))
call(f"{home_path}/tasks", "POST", {"title": "Synthetic shared chore", "task_type": "household_chore"}, member, (201,))
call(f"{home_path}/tasks", "POST", {"title": "Rejected self-care", "task_type": "self_care"}, owner, (422,))
private = call("/api/v2/projects", "POST", {"title": "Synthetic private area", "area_visibility": "private"}, owner, (201,))["id"]
private_path = f"/api/v2/projects/{private}"
call(f"{private_path}/users", "POST", {"username": member_name, "permission": 1}, owner, (403,))
parent = call(f"{private_path}/tasks", "POST", {"title": "Synthetic parent", "task_type": "self_care", "effort": 12}, owner, (201,))
task = f"/api/v2/tasks/{parent['id']}"
breakdown = f"{task}/breakdown"
call(breakdown, "POST", {"steps": [{"title": f"{prefix} Step {i}", "effort": 5} for i in range(1, 6)]}, owner, (201,))
summary = call(breakdown, token=owner)
assert summary["effort"] == 25 and summary["has_steps"]
call(breakdown, token=member, wanted=(403, 404))
plan_path = "/api/v2/task-plan?budget=25&timezone=UTC"
plan = call(plan_path, token=owner)
selected = [item for item in plan["selected"] if prefix in item["title"] or item["id"] == parent["id"]]
assert [item["title"] for item in selected] == [f"{prefix} Step 1"], selected
assert all(prefix not in item["title"] for item in call(plan_path, token=member)["selected"])
first = f"/api/v2/tasks/{selected[0]['id']}"
call(first, "PATCH", [{"op": "add", "path": "/effort", "value": 7}], owner, content_type="application/json-patch+json")
summary = call(breakdown, token=owner)
assert summary["effort"] == 27 and summary["has_steps"]
call(first, "PATCH", [{"op": "add", "path": "/done", "value": True}], owner, content_type="application/json-patch+json")
selected = [item for item in call(plan_path, token=owner)["selected"] if prefix in item["title"]]
assert [item["title"] for item in selected] == [f"{prefix} Step 2"], selected
print(f"Hosted HTTP smoke passed. Synthetic parent task ID {parent['id']}.")
