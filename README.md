# Package Tracking System on OpenShift (SLB 423 Phase 3)

A package delivery tracker made of four parts:

- **MySQL** database (`tracker-db`)
- **identity** service (Go, port 8081): login and users
- **orders** service (Go, port 8080): packages and orders
- **frontend** (Angular served by nginx, port 8080), which forwards `/api/auth` to identity and `/api` to orders

Phase 1 built the app, Phase 2 put it in containers (images on Docker Hub), and Phase 3 runs it on OpenShift with a public Route.

## Tools used

- Red Hat OpenShift (Developer Sandbox) and the `oc` CLI
- Podman / Docker Hub for the images from Phase 2:
  - `docker.io/saraelarman/tracker-db:1.0`
  - `docker.io/saraelarman/tracker-backend:1.0`
  - `docker.io/saraelarman/tracker-frontend:1.0`
- Git and GitHub

## The YAML files (`openshift/`)

| File | Objects | What it does |
|------|---------|--------------|
| `00-secret.yaml` | Secret `tracker-secrets` | Database passwords, MySQL DSN, JWT secret, internal API key, admin password. |
| `01-database.yaml` | PersistentVolumeClaim `tracker-db-data`, Service `db`, Deployment `tracker-db` | MySQL with a volume so data survives restarts. Data is kept in `/var/lib/mysql/data` so the volume's `lost+found` folder does not break MySQL. |
| `02-backend.yaml` | Services `identity`, `orders`, Deployments `tracker-identity`, `tracker-orders` | The two Go services, both from the backend image, reading secrets from `tracker-secrets`. |
| `03-frontend-route.yaml` | ConfigMap `frontend-nginx`, Service `frontend`, Deployment `tracker-frontend`, Route `package-tracker` | nginx on port 8080 (OpenShift runs pods as a random non-root user, which cannot use port 80), and a public HTTPS Route. |

## How to run

1. Log in to OpenShift (in the web console: your name > **Copy login command**, or open the **OpenShift command line** terminal from the console).
2. Clone the repo and apply the files:

   ```
   git clone -b phase3 https://github.com/MohA39/ToolsProject
   cd ToolsProject
   oc apply -f openshift/
   ```

3. Wait until every pod is `Running`:

   ```
   oc get pods
   ```

4. Get the public URL and open it in a browser:

   ```
   oc get route package-tracker
   ```

Default admin login: `admin@tracker.local` / `Admin12345` (from Phase 2).

## Useful `oc` commands

```
oc get all                       # everything in the project
oc logs deploy/tracker-identity  # logs of a service
oc describe pod <name>           # why a pod is not starting
oc delete -f openshift/          # remove the whole app
```

If you use the web console instead of the CLI, **+ > Import YAML** and pasting each file in order (00 to 03) does the same as `oc apply`.
