#!/usr/bin/env python3
"""Create the reviewed private staging worker/schedule. Dry-run by default.

No owner credential, migration, seed, API update or broad project IAM grant.
An existing target is refused; inspect partial execution before resuming.
"""
import argparse
import json
import pathlib
import re
import subprocess
import tempfile

PROJECT = "nusa-staging-hedaedike"
NUMBER = "299028666737"
REGION = "europe-west1"
SERVICE = "nusa-worker-staging"
JOB = "nusa-worker-every-minute"
SCHEDULER = f"nusa-scheduler@{PROJECT}.iam.gserviceaccount.com"
REPOSITORY = f"{REGION}-docker.pkg.dev/{PROJECT}/nusa/game@sha256:"


def cloud(*args):
    return subprocess.check_output(
        ["gcloud", *args, f"--project={PROJECT}", "--quiet"], text=True
    ).strip()


def rows(*args):
    return json.loads(cloud(*args, "--format=json"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--image", required=True)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    if not re.fullmatch(re.escape(REPOSITORY) + r"[0-9a-f]{64}", args.image):
        parser.error("require immutable digest in the existing NUSA repository")
    template = pathlib.Path(__file__).with_name("worker-http.yaml").read_text()
    if template.count("NUSA_REVIEWED_WORKER_IMAGE") != 1:
        raise SystemExit("unexpected manifest template")
    manifest = template.replace("NUSA_REVIEWED_WORKER_IMAGE", args.image)
    print(json.dumps({
        "project": PROJECT, "region": REGION, "image": args.image,
        "service": SERVICE, "schedule": "* * * * *", "timezone": "Etc/UTC",
        "identity": SCHEDULER, "invoker_scope": SERVICE,
        "runtime_secret_reference": "nusa-worker-database-url:1",
        "apply": args.apply,
    }, indent=2))
    if not args.apply:
        print(manifest)
        return
    if cloud("projects", "describe", PROJECT, "--format=value(projectNumber)") != NUMBER:
        raise SystemExit("project number mismatch")
    # Query succeeds or fails closed. Never interpret arbitrary describe errors
    # as permission to overwrite a pre-existing resource.
    if any(x["metadata"]["name"] == SERVICE for x in rows("run", "services", "list", f"--region={REGION}")):
        raise SystemExit("worker service exists; inspect instead of overwriting")
    if any(x["email"] == SCHEDULER for x in rows("iam", "service-accounts", "list")):
        raise SystemExit("scheduler identity exists; inspect its policy first")
    cloud("services", "enable", "cloudscheduler.googleapis.com")
    if any(x["name"].split("/")[-1] == JOB for x in rows("scheduler", "jobs", "list", f"--location={REGION}")):
        raise SystemExit("scheduler job exists; refusing overwrite")
    cloud("iam", "service-accounts", "create", "nusa-scheduler", "--display-name=NUSA staging worker invoker")
    with tempfile.TemporaryDirectory(prefix="nusa-worker-review-") as directory:
        file = pathlib.Path(directory) / "worker.yaml"
        file.write_text(manifest)
        cloud("run", "services", "replace", str(file), f"--region={REGION}")
    service = rows("run", "services", "describe", SERVICE, f"--region={REGION}")
    if not any(x["type"] == "Ready" and x["status"] == "True" for x in service["status"]["conditions"]):
        raise SystemExit("worker is not Ready; schedule not created")
    url = service["status"]["url"].rstrip("/")
    policy = rows("run", "services", "get-iam-policy", SERVICE, f"--region={REGION}")
    if policy.get("bindings"):
        raise SystemExit("unexpected initial worker IAM; schedule not created")
    cloud("run", "services", "add-iam-policy-binding", SERVICE, f"--region={REGION}",
          f"--member=serviceAccount:{SCHEDULER}", "--role=roles/run.invoker")
    policy = rows("run", "services", "get-iam-policy", SERVICE, f"--region={REGION}")
    expected = [{"role": "roles/run.invoker", "members": [f"serviceAccount:{SCHEDULER}"]}]
    if policy.get("bindings") != expected:
        raise SystemExit("unexpected worker IAM; schedule not created")
    # Create last: every earlier failure leaves no recurring world mutations.
    # Retry is disabled at Scheduler; durable jobs retry on later minute runs.
    cloud("scheduler", "jobs", "create", "http", JOB, f"--location={REGION}",
          "--schedule=* * * * *", "--time-zone=Etc/UTC", f"--uri={url}/run",
          "--http-method=POST", "--headers=Content-Type=application/json",
          "--message-body={}", f"--oidc-service-account-email={SCHEDULER}",
          f"--oidc-token-audience={url}", "--attempt-deadline=120s",
          "--max-retry-attempts=0", "--max-retry-duration=0s",
          "--description=NUSA private synchronous worker; no migrations or seed")
    print(json.dumps({"worker_url": url, "iam": policy, "scheduler": rows(
        "scheduler", "jobs", "describe", JOB, f"--location={REGION}")}, indent=2))


if __name__ == "__main__":
    main()
