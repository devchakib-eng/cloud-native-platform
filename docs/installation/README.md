# Installation — Cloud Native Platform

## 1. Présentation

Ce document décrit comment installer et déployer **Cloud Native Platform** sur un cluster Kubernetes.

L'architecture utilise :

- **Go** pour le backend HTTP.
- **PostgreSQL 16** pour la persistance des données.
- **Kubernetes** pour exécuter le backend et la base de données.
- **GitHub Container Registry (GHCR)** pour héberger l'image du backend.
- **Argo CD** pour synchroniser les manifestes Kubernetes depuis Git.

Le déploiement est géré selon une approche GitOps : Argo CD surveille la branche `main` du dépôt et synchronise les ressources présentes dans `kubernetes/`.

Dépôt GitHub :

https://github.com/devchakib-eng/cloud-native-platform

## 2. Architecture déployée

Les ressources Kubernetes sont réparties dans les répertoires suivants :

```text
kubernetes/
├── namespaces/
│   └── cloud-platform.yaml
├── application/
│   ├── deployment.yaml
│   └── service.yaml
├── database/
│   ├── postgres-service.yaml
│   ├── postgres-headless-service.yaml
│   └── postgres-statefulset.yaml
├── networking/
├── security/
└── storage/
```

Les ressources principales sont :

| Ressource | Fonction |
|---|---|
| Namespace `cloud-platform` | Isole les ressources du projet. |
| Deployment `cloud-native-platform` | Exécute quatre réplicas du backend. |
| Service `cloud-native-platform-service` | Expose le backend sur le port 80 du cluster et transmet vers le port 8080. |
| StatefulSet `postgres` | Exécute PostgreSQL avec une identité stable. |
| Service `postgres-service` | Permet au backend de joindre PostgreSQL. |
| Service `postgres-headless` | Fournit l'identité réseau stable du StatefulSet. |
| PVC `postgres-data-postgres-0` | Stocke les données PostgreSQL de manière persistante. |

## 3. Prérequis

Avant de commencer, disposer de :

- Un cluster Kubernetes fonctionnel.
- `kubectl` configuré pour accéder au cluster.
- Un pilote CSI compatible avec la StorageClass utilisée.
- Une StorageClass nommée `csi-hostpath-wffc`, ou une adaptation du manifeste PostgreSQL vers une StorageClass disponible.
- Un accès réseau permettant de récupérer les images du projet et de PostgreSQL.
- Une image backend disponible dans GHCR et accessible aux nœuds Kubernetes.

Argo CD sera installé dans la section 5.

Pour vérifier l'accès au cluster :

```bash
kubectl cluster-info
kubectl get nodes -o wide
```

Vérifier les StorageClasses disponibles :

```bash
kubectl get storageclass
```

### 3.1. Stockage CSI

Le StatefulSet PostgreSQL utilise actuellement :

```yaml
storageClassName: csi-hostpath-wffc
```

Cette StorageClass utilise le provisionneur :

```yaml
provisioner: hostpath.csi.k8s.io
reclaimPolicy: Delete
volumeBindingMode: WaitForFirstConsumer
```

Deux éléments distincts sont nécessaires :

1. Le pilote CSI `hostpath.csi.k8s.io`, qui assure le provisionnement et la gestion des volumes.
2. La StorageClass `csi-hostpath-wffc`, qui définit les paramètres utilisés lors de la création des volumes.

Le pilote CSI doit être installé et opérationnel avant le déploiement de PostgreSQL. La création de la StorageClass ne suffit pas à installer le pilote.

La StorageClass doit être créée sur le cluster si elle n'existe pas déjà. Son manifeste est :

```yaml
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: csi-hostpath-wffc
provisioner: hostpath.csi.k8s.io
reclaimPolicy: Delete
volumeBindingMode: WaitForFirstConsumer
```

Enregistrer ce manifeste dans un fichier, par exemple `csi-hostpath-wffc.yaml`, puis l'appliquer :

```bash
kubectl apply -f csi-hostpath-wffc.yaml
```

Vérifier son existence :

```bash
kubectl get storageclass csi-hostpath-wffc
```

**Important :** CSI Hostpath est utilisé dans notre laboratoire. Il ne constitue pas à lui seul une solution de stockage hautement disponible pour une base de données de production.

La politique `Delete` implique également un risque de suppression du volume associé lors de la suppression du PVC.

Sur un autre cluster, adapter `storageClassName` au système de stockage disponible.

## 4. Préparer le namespace et le Secret PostgreSQL

### 4.1. Créer le namespace

Depuis la racine du dépôt :

```bash
kubectl apply -f kubernetes/namespaces/cloud-platform.yaml
```

Vérifier sa création :

```bash
kubectl get namespace cloud-platform
```

### 4.2. Créer le Secret PostgreSQL

Le backend et le StatefulSet PostgreSQL utilisent le Secret Kubernetes :

```text
postgres-credentials
```

Il contient trois clés :

- `POSTGRESQL_USER`
- `POSTGRESQL_PASSWORD`
- `POSTGRESQL_DATABASE`

Le Secret doit être créé avant le démarrage des Pods qui le référencent.

Saisir le mot de passe sans l'afficher :

```bash
read -s -p "PostgreSQL password: " POSTGRESQL_PASSWORD
echo
```

Créer le Secret :

```bash
kubectl create secret generic postgres-credentials \
  -n cloud-platform \
  --from-literal=POSTGRESQL_USER=appuser \
  --from-literal=POSTGRESQL_PASSWORD="$POSTGRESQL_PASSWORD" \
  --from-literal=POSTGRESQL_DATABASE=appdb
```

Effacer ensuite la variable de l'environnement courant :

```bash
unset POSTGRESQL_PASSWORD
```

Vérifier uniquement la présence du Secret :

```bash
kubectl describe secret postgres-credentials -n cloud-platform
```

Si le Secret existe déjà, ne pas exécuter à nouveau la commande `kubectl create secret` : elle échouera car la ressource existe. Vérifier alors que ses clés et ses valeurs correspondent à la configuration attendue.

Ne pas afficher les valeurs du Secret et ne jamais les enregistrer dans Git.

**Sécurité :** les valeurs d'un Secret Kubernetes sont encodées en Base64, ce qui ne constitue pas un chiffrement. Pour un environnement sensible, configurer le chiffrement des Secrets au repos et utiliser une gestion appropriée des secrets.

## 5. Installer Argo CD

### 5.1. Créer le namespace Argo CD

Sur un nouveau cluster :

```bash
kubectl create namespace argocd
```

### 5.2. Installer Argo CD

Notre environnement utilise Argo CD v3.6.6.

Pour reproduire cette version, utiliser son manifeste versionné :

```bash
kubectl apply -n argocd \
  --server-side \
  --force-conflicts \
  -f https://raw.githubusercontent.com/argoproj/argo-cd/v3.6.6/manifests/install.yaml
```

Cette installation crée les composants nécessaires au fonctionnement d'Argo CD.

Attendre que les Deployments deviennent disponibles :

```bash
kubectl wait \
  --for=condition=Available \
  deployment \
  --all \
  -n argocd \
  --timeout=300s
```

Vérifier également le StatefulSet du contrôleur :

```bash
kubectl rollout status \
  statefulset/argocd-application-controller \
  -n argocd \
  --timeout=300s
```

Vérifier les Pods :

```bash
kubectl get pods -n argocd
```

Vérifier les Services :

```bash
kubectl get services -n argocd
```

## 6. Créer l'Application Argo CD

Depuis la racine du dépôt, valider le manifeste :

```bash
kubectl apply \
  --dry-run=server \
  -f gitops/application.yaml
```

Créer ensuite l'Application :

```bash
kubectl apply -f gitops/application.yaml
```

Le manifeste configure Argo CD avec les paramètres suivants :

| Paramètre | Valeur |
|---|---|
| Dépôt Git | `https://github.com/devchakib-eng/cloud-native-platform.git` |
| Branche | `main` |
| Chemin | `kubernetes` |
| Synchronisation récursive | `true` |
| Namespace de destination | `cloud-platform` |
| Synchronisation automatique | Activée |
| Pruning | Désactivé |

Argo CD récupère les manifestes du dépôt et les synchronise avec le cluster.

Le fichier `gitops/application.yaml` sert au bootstrap initial de l'Application. L'Application surveille ensuite `kubernetes/`, et non le répertoire `gitops/`.

Vérifier l'Application :

```bash
kubectl get application cloud-native-platform -n argocd
```

Si la CLI Argo CD est installée et accessible dans le `PATH` :

```bash
argocd app get cloud-native-platform
```

Si la CLI est installée dans `~/.local/bin`, utiliser :

```bash
~/.local/bin/argocd app get cloud-native-platform
```

Une synchronisation manuelle peut être déclenchée avec :

```bash
argocd app sync cloud-native-platform
```

Ou, si la CLI se trouve dans `~/.local/bin` :

```bash
~/.local/bin/argocd app sync cloud-native-platform
```

La synchronisation automatique est toutefois configurée dans le manifeste.

## 7. Vérifier PostgreSQL et initialiser le schéma

### 7.1. Attendre PostgreSQL

Vérifier le StatefulSet :

```bash
kubectl get statefulset postgres -n cloud-platform
```

Attendre que son Pod soit prêt :

```bash
kubectl rollout status \
  statefulset/postgres \
  -n cloud-platform \
  --timeout=300s
```

Vérifier le PVC :

```bash
kubectl get pvc -n cloud-platform
```

Le PVC `postgres-data-postgres-0` doit être `Bound`.

### 7.2. Appliquer la migration SQL

Le fichier :

```text
application/backend-go/migrations/001_create_visitors.sql
```

crée la table `visitors`.

Le backend ne crée pas automatiquement cette table. La migration doit donc être exécutée une fois sur la base de données cible.

Depuis la racine du dépôt :

```bash
kubectl exec -i -n cloud-platform postgres-0 -- \
  sh -c 'PGPASSWORD="$POSTGRESQL_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRESQL_USER" -d "$POSTGRESQL_DATABASE"' \
  < application/backend-go/migrations/001_create_visitors.sql
```

Cette commande transmet le contenu du fichier SQL à PostgreSQL dans le conteneur.

**Attention :** cette migration utilise `CREATE TABLE` sans `IF NOT EXISTS`. Ne pas la réexécuter sur une base où la table existe déjà.

Vérifier le schéma :

```bash
kubectl exec -n cloud-platform postgres-0 -- \
  sh -c 'PGPASSWORD="$POSTGRESQL_PASSWORD" psql -U "$POSTGRESQL_USER" -d "$POSTGRESQL_DATABASE" -c "\d visitors"'
```

**Ordre de démarrage :** le backend attend que PostgreSQL accepte les connexions avant de démarrer son serveur HTTP. En revanche, il ne vérifie pas automatiquement la présence de la table `visitors`.

Par conséquent, les Pods backend peuvent devenir opérationnels avant l'exécution de la migration. Les opérations de lecture et d'écriture des visiteurs ne fonctionneront correctement qu'après la création de cette table.

## 8. Vérifier le backend

Vérifier les Deployments :

```bash
kubectl get deployments -n cloud-platform
```

Vérifier les Pods :

```bash
kubectl get pods -n cloud-platform -o wide
```

Vérifier les Services :

```bash
kubectl get services -n cloud-platform
```

Le Deployment actuel demande quatre réplicas du backend.

Attendre la fin du rollout :

```bash
kubectl rollout status \
  deployment/cloud-native-platform \
  -n cloud-platform \
  --timeout=300s
```

Vérifier les images utilisées :

```bash
kubectl get deployment cloud-native-platform \
  -n cloud-platform \
  -o jsonpath='{.spec.template.spec.containers[0].image}{"\n"}'
```

L'image est publiée dans GHCR. Le workflow CI/CD met à jour le tag dans `kubernetes/application/deployment.yaml` après une publication réussie.

## 9. Tester l'API

Le Service Kubernetes du backend est de type `ClusterIP`. Pour accéder temporairement à l'API depuis la machine locale, utiliser un port-forward :

```bash
kubectl port-forward \
  -n cloud-platform \
  svc/cloud-native-platform-service \
  8080:80
```

Laisser cette commande active dans un terminal.

Dans un autre terminal, tester la racine :

```bash
curl http://localhost:8080/
```

Réponse attendue :

```text
Cloud Native Platform API
```

Tester les informations de l'API :

```bash
curl http://localhost:8080/api/v1/info
```

Tester la création d'un visiteur :

```bash
curl -X POST http://localhost:8080/api/v1/visitors \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice"}'
```

Tester la récupération des visiteurs :

```bash
curl http://localhost:8080/api/v1/visitors
```

La création doit retourner le statut HTTP `201 Created` avec les informations du visiteur créé.

## 10. Dépannage

### Le Pod PostgreSQL reste en attente

Vérifier le PVC :

```bash
kubectl get pvc -n cloud-platform
```

Vérifier les événements :

```bash
kubectl get events -n cloud-platform --sort-by=.metadata.creationTimestamp
```

Vérifier que le pilote CSI et la StorageClass sont disponibles.

### Le backend ne démarre pas

Consulter les logs :

```bash
kubectl logs deployment/cloud-native-platform -n cloud-platform
```

Vérifier le Secret :

```bash
kubectl describe secret postgres-credentials -n cloud-platform
```

Vérifier que PostgreSQL est prêt et accessible.

Le backend tente de se connecter à PostgreSQL avant de démarrer le serveur HTTP. Il effectue des tentatives espacées de deux secondes, avec un délai initial maximal de 60 secondes.

### L'API retourne une erreur sur les visiteurs

Vérifier que la migration SQL a été exécutée :

```bash
kubectl exec -n cloud-platform postgres-0 -- \
  sh -c 'PGPASSWORD="$POSTGRESQL_PASSWORD" psql -U "$POSTGRESQL_USER" -d "$POSTGRESQL_DATABASE" -c "\dt"'
```

La table `visitors` doit être présente.

### Argo CD indique une erreur de synchronisation

Vérifier l'Application :

```bash
argocd app get cloud-native-platform
```

Si la CLI se trouve dans `~/.local/bin` :

```bash
~/.local/bin/argocd app get cloud-native-platform
```

Vérifier les ressources :

```bash
kubectl get all -n cloud-platform
```

Consulter les événements :

```bash
kubectl get events -n cloud-platform --sort-by=.metadata.creationTimestamp
```

## 11. Notes importantes

- Le Secret PostgreSQL est créé séparément et n'est pas stocké dans Git.
- La migration SQL est exécutée séparément ; elle n'est pas automatiquement lancée par le backend.
- Le stockage Hostpath correspond à notre laboratoire et doit être adapté à un environnement de production.
- La politique `Prune=false` empêche Argo CD de supprimer automatiquement les ressources retirées des manifestes Git.
- La synchronisation automatique est activée, mais `selfHeal` n'est pas explicitement activé.
- Le déploiement dépend de la disponibilité de l'image GHCR référencée dans le manifeste.
- Une sauvegarde de PostgreSQL doit être prévue avant toute opération susceptible de supprimer ou de remplacer son stockage.
