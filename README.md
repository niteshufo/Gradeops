# GradeOps: end-to-end DevOps platform

A small, stateless **SGPA calculator API** (Go, standard library only) with a complete delivery
pipeline around it: CI/CD, containers, Kubernetes, Terraform, monitoring, logging, security
controls, blue-green releases and rollback.

```
git push -> GitHub Actions: test + security -> deploy test on kind -> push image to GHCR
                                                                         |
                                           manual "deploy-production" workflow
                                                                         v
Terraform -> namespaces, quota, limits          Service "gradeops" (selector: blue | green)
                                                  |-- Deployment gradeops-blue  (2-4 pods)
                                                  `-- Deployment gradeops-green (2-4 pods)
Prometheus <- /metrics          Alloy -> Loki <- JSON logs
```

## Layout

| Path | Contents |
|---|---|
| `app/` | Go source and unit tests |
| `Dockerfile`, `Dockerfile.local` | Multi-stage image; offline variant |
| `.github/workflows/` | CI/CD and manual production release |
| `k8s/` | Application and monitoring manifests |
| `terraform/` | Namespaces, resource quota, limit range |
| `monitoring/` | Prometheus, alert rules and tests, Loki, Alloy, Grafana dashboard |
| `scripts/` | install, deploy, rollback, monitoring, load |
| `samples/` | Sample request and sample application logs |
| `docs/` | Report, screenshots and command output from a real run |

## Run it

Needs Linux, macOS or WSL with Docker, [kind](https://kind.sigs.k8s.io/), kubectl,
Terraform (or OpenTofu), bash and curl.

```bash
# 1. Cluster
kind create cluster --name gradeops

# 2. Two image versions, loaded into the cluster
for v in 1.0.0 1.1.0; do
  docker build --build-arg VERSION=$v -t gradeops:$v .
  kind load docker-image gradeops:$v --name gradeops
done

# 3. Infrastructure
cd terraform && terraform init && terraform apply && cd ..

# 4. First install (blue is live)
scripts/install.sh gradeops:1.0.0

# 5. Monitoring and logging
scripts/monitoring.sh

# 6. Release, simulate a bad release, roll back
scripts/deploy.sh gradeops:1.1.0
FAIL_READY=true ROLLOUT_TIMEOUT=30s scripts/deploy.sh gradeops:1.1.0   # expected to fail
scripts/rollback.sh
```

Try the API:

```bash
kubectl -n gradeops port-forward svc/gradeops 8080:80
# in another terminal
curl -X POST http://127.0.0.1:8080/api/sgpa -d @samples/request.json     # {"sgpa":8.5}
scripts/load.sh http://127.0.0.1:8080 200
```

Note: a port-forward stays attached to one pod. Restart it after a blue-green switch.

Prometheus: `kubectl -n monitoring port-forward svc/prometheus 9090:9090`

Loki:

```bash
kubectl -n monitoring port-forward svc/loki 3100:3100
curl -G http://127.0.0.1:3100/loki/api/v1/query_range \
  --data-urlencode 'query={app="gradeops"} | json | status="400"'
```

Clean up: `kind delete cluster --name gradeops`

## API

| Route | Purpose |
|---|---|
| `GET /` | Version and live colour |
| `POST /api/sgpa` | `{"courses":[{"credits":4,"grade":"A+"}]}`; grades O, A+, A, B+, B, C, P, F |
| `GET /healthz`, `GET /readyz` | Liveness and readiness |
| `GET /metrics` | Prometheus metrics |

## Release strategy

`deploy.sh` updates the idle colour, waits for its rollout, runs a smoke test against it and only
then changes the Service selector. On failure it restores the idle colour and leaves traffic
unchanged. `rollback.sh` tests the standby colour and switches back to it.
Both colours stay running, which costs double the pods but makes rollback quick.

## CI/CD setup on GitHub

- `ci-cd` runs on every push and pull request. No secrets are needed.
- The `publish` job pushes `ghcr.io/<owner>/<repo>:<sha>` from `main`.
- `deploy-production` is manual. It needs an already installed cluster that GitHub can reach,
  the secret `KUBE_CONFIG` (base64 kubeconfig) and an environment named `production`.
  The cluster must be able to pull the image (make the package public or add a pull secret).

## What has been verified

The files in `docs/evidence/` come from a run on a **single-node k3s v1.31.4** cluster using
OpenTofu 1.9.0. Images were built with `Dockerfile.local`; Prometheus, Loki and Alloy images were
packaged from their release binaries because image registries were not reachable.

Not yet verified:

- GitHub Actions workflows (checked with `actionlint` only)
- The multi-stage `Dockerfile` (needs a pull of the Go base image)
- Go vulnerability scan (`govulncheck` runs in CI)
- Grafana dashboard JSON (Grafana was not installed)
- The kind-based steps above and HashiCorp Terraform

## Limitations

Monitoring storage is temporary (`emptyDir`), alerts are not sent to any channel, there is no TLS
or ingress, and the single-node cluster gives no node-level high availability.
