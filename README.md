# Package Tracking System on OpenShift (SLB 423 Phase 3)

A package delivery tracker made of four parts:

- **MySQL** database (`tracker-db`)
- **identity** service (Go, port 8081): login and users
- **orders** service (Go, port 8080): packages and orders
- **frontend** (Angular served by nginx, port 8080), which forwards `/api/auth` to identity and `/api` to orders

Phase 1 built the app, Phase 2 put it in containers (images on Docker Hub), and Phase 3 runs it on OpenShift with a public Route.
The bonus parts (S2I and an OpenShift Pipeline) are at the end.

## Tools used

- Red Hat OpenShift (Developer Sandbox) and the `oc` CLI
- Podman / Docker Hub for the images from Phase 2:
  - `docker.io/saraelarman/tracker-db:1.0`
  - `docker.io/saraelarman/tracker-backend:1.0`
  - `docker.io/saraelarman/tracker-frontend:1.0`
- Git and GitHub
- Bonus: OpenShift S2I with the Red Hat builder images `ubi9/go-toolset`, `ubi9/nodejs-24` and `ubi9/nginx-126`
- Bonus: OpenShift Pipelines (Tekton), already installed in the Developer Sandbox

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
   git clone https://github.com/MohA39/ToolsProject
   cd ToolsProject
   oc apply -f openshift/
   ```

   `oc apply -f openshift/` only applies the files directly in `openshift/`, not the bonus folders below.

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

## Bonus 1: Source-to-Image (S2I)

With S2I, OpenShift builds the backend and frontend images itself from this GitHub repo (`master` branch), using Red Hat builder images instead of our Containerfiles. The database still uses the Phase 2 image.

| File | What it does |
|------|--------------|
| `openshift/s2i/10-builds.yaml` | ImageStreams and BuildConfigs: `tracker-backend` (Go), `tracker-frontend-build` (Angular with Node.js) and `tracker-frontend` (copies the built site into nginx) |
| `openshift/s2i/11-backend.yaml` | identity and orders, using the `tracker-backend` image |
| `openshift/s2i/12-frontend.yaml` | frontend and the Route, using the `tracker-frontend` image |
| `Backend/.s2i/bin/` | our own S2I scripts, because the default Go script only builds one program and we have two |
| `Frontend/.s2i/bin/assemble` | builds Angular in production mode |
| `Frontend/nginx-default-cfg/tracker.conf` | the nginx rules for `/api`, added to the nginx image by S2I |

The Deployments have an `image.openshift.io/triggers` annotation, so they redeploy by themselves after a new build.

```
oc apply -f openshift/00-secret.yaml -f openshift/01-database.yaml
oc apply -f openshift/s2i/10-builds.yaml
oc start-build tracker-backend --follow
oc start-build tracker-frontend-build --follow
oc start-build tracker-frontend --follow
oc apply -f openshift/s2i/11-backend.yaml -f openshift/s2i/12-frontend.yaml
oc get route package-tracker
```

## Bonus 2: OpenShift Pipeline

`openshift/pipeline/20-pipeline.yaml` is a Tekton pipeline that does all of the above in one run:

fetch-source -> test-backend (`go test`) -> apply-build-config -> build-backend and build-frontend -> deploy

```
oc apply -f openshift/pipeline/20-pipeline.yaml
oc create -f openshift/pipeline/21-pipelinerun.yaml
```

The run uses `oc create` instead of `oc apply` because it has `generateName`, so every run gets a new name. You can follow it in the web console under **Pipelines**, or start it from there (pick **VolumeClaimTemplate** for the workspace). The app URL is printed at the end of the `deploy` task log.
