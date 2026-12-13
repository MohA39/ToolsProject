# Package Tracking System on OpenShift


- `docker.io/saraelarman/tracker-db:1.0`
- `docker.io/saraelarman/tracker-backend:1.0`
- `docker.io/saraelarman/tracker-frontend:1.0`

## Requirements

- Access to an OpenShift cluster and the `oc` CLI.
- The three images must exist in a registry and be pullable by the cluster.
- Select or create an OpenShift project before deploying.

## 1. Create/select a project

```bash
oc new-project package-tracker
# If it already exists:
oc project package-tracker
```

## 2. Create the Secret

Run in Bash. These commands generate fresh credentials locally and store them in OpenShift. Do not commit generated values to Git.

```bash
DB_ROOT_PASSWORD="$(openssl rand -hex 24)"
DB_PASSWORD="$(openssl rand -hex 24)"
JWT_SECRET="$(openssl rand -hex 32)"
INTERNAL_API_KEY="$(openssl rand -hex 24)"
ADMIN_PASSWORD="$(openssl rand -hex 16)"
MYSQL_DSN="tracker:${DB_PASSWORD}@tcp(db:3306)/package_tracker?parseTime=true"

oc create secret generic tracker-secrets \
  --from-literal=MYSQL_ROOT_PASSWORD="${DB_ROOT_PASSWORD}" \
  --from-literal=MYSQL_PASSWORD="${DB_PASSWORD}" \
  --from-literal=MYSQL_DSN="${MYSQL_DSN}" \
  --from-literal=JWT_SECRET="${JWT_SECRET}" \
  --from-literal=INTERNAL_API_KEY="${INTERNAL_API_KEY}" \
  --from-literal=ADMIN_PASSWORD="${ADMIN_PASSWORD}"
```

Save the generated admin password securely. The initial admin email is `admin@tracker.local`.

## 3. Apply the manifests

Run from the repository root:

```bash
oc apply -f openshift/01-database.yaml
oc apply -f openshift/02-backend.yaml
oc apply -f openshift/03-frontend-route.yaml
```

## 4. Check deployment and public Route

```bash
oc get pods -w
oc get services
oc get route package-tracker
```

Open the Route host shown by the last command.

## 5. Troubleshooting

```bash
oc get pods
oc describe pod <pod-name>
oc logs deployment/tracker-db
oc logs deployment/tracker-identity
oc logs deployment/tracker-orders
oc logs deployment/tracker-frontend
```

- `ImagePullBackOff`: confirm the image tags exist and the registry allows pulls, or configure an image pull secret.
- Database pod permission errors: inspect pod events and MySQL logs. The upstream MySQL image may need adjustments for the cluster's restricted arbitrary-UID security policy.
- Login/database errors: confirm the Secret exists and MySQL initialized successfully.

## OpenShift/Kubernetes objects

- PersistentVolumeClaim: persistent MySQL data.
- Deployment: runs each workload.
- Service: stable internal networking.
- Secret: stores credentials and application keys.
- Route: exposes the frontend over HTTPS.
