# Architecture GitOps — Cloud Native Platform

## 1. Introduction

Ce document présente l'architecture GitOps utilisée dans le projet
Cloud Native Platform.

L'objectif est de gérer les ressources Kubernetes à partir d'un dépôt Git
et de confier à Argo CD la surveillance et la synchronisation de ces
ressources avec le cluster Kubernetes.

Le dépôt Git représente la source de vérité de l'état désiré pour les
ressources gérées par Argo CD.

Le fonctionnement repose sur trois principes :

- Déclarer l'état souhaité dans des manifestes Kubernetes.
- Versionner ces manifestes dans Git.
- Utiliser Argo CD pour comparer l'état déclaré avec l'état réel
  du cluster et appliquer les changements demandés.

## 2. Architecture générale

### 2.1 Composants

| Composant | Responsabilité |
|---|---|
| Développeur | Modifie les manifestes et le code source. |
| Git local | Enregistre les modifications et leur historique. |
| GitHub | Héberge le dépôt distant. |
| GitHub Actions | Exécute les tests, construit l'image Docker et automatise la mise à jour du manifeste GitOps. |
| GitHub Container Registry (GHCR) | Stocke les images Docker publiées. |
| Argo CD Repo Server | Récupère le dépôt et génère les manifestes à appliquer. |
| Argo CD Application Controller | Compare l'état désiré avec l'état réel et orchestre la synchronisation. |
| Kubernetes API Server | Reçoit et valide les modifications des ressources Kubernetes. |
| Deployment Controller | Veille à ce que le Deployment respecte le nombre de réplicas demandé. |
| ReplicaSet Controller | Veille à ce que le nombre de Pods corresponde à celui demandé par le ReplicaSet. |
| Scheduler | Sélectionne un nœud pour les Pods qui ne sont pas encore planifiés. |
| Kubelet | Gère les Pods sur son nœud et demande au runtime de démarrer les conteneurs. |
| containerd | Télécharge si nécessaire les images et exécute les conteneurs. |

### 2.2 Schéma de l'architecture

```mermaid
flowchart TD
    DEV["Développeur"]
    LOCAL["Dépôt Git local"]
    GITHUB["GitHub - Branche main"]
    REPO["Argo CD Repo Server"]
    CONTROLLER["Argo CD Application Controller"]
    API["Kubernetes API Server"]
    DEPLOY["Deployment Controller"]
    RS["ReplicaSet Controller"]
    SCHED["Kubernetes Scheduler"]
    KUBELET["Kubelet"]
    RUNTIME["containerd"]
    POD["Pods backend"]

    DEV --> LOCAL
    LOCAL -->|"git commit"| LOCAL
    LOCAL -->|"git push"| GITHUB
    GITHUB -->|"Récupération du dépôt"| REPO
    REPO -->|"Manifestes générés"| CONTROLLER
    CONTROLLER -->|"Comparaison et synchronisation"| API
    API --> DEPLOY
    DEPLOY --> RS
    RS --> SCHED
    SCHED --> KUBELET
    KUBELET --> RUNTIME
    RUNTIME --> POD
    POD -.->|"État réel observé"| API
    API -.->|"État observé"| CONTROLLER
```

Ce schéma représente le chemin général des modifications.

Argo CD ne crée pas directement les Pods. Il applique les ressources
déclarées dans Git via l'API Kubernetes. Ce sont ensuite les contrôleurs
Kubernetes qui assurent la création et la gestion des Pods.

## 3. Organisation des manifestes Kubernetes

Les ressources Kubernetes gérées par Argo CD se trouvent dans le
répertoire `kubernetes/`.

Structure actuelle :

```text
kubernetes/
├── namespaces/
│   └── cloud-platform.yaml
├── application/
│   ├── deployment.yaml
│   └── service.yaml
└── database/
    ├── postgres-headless-service.yaml
    ├── postgres-service.yaml
    └── postgres-statefulset.yaml
```

### 3.1 Namespace

Fichier :

`kubernetes/namespaces/cloud-platform.yaml`

Il définit le namespace `cloud-platform`, dans lequel sont déployées
les ressources de notre plateforme.

### 3.2 Backend

Fichiers :

- `kubernetes/application/deployment.yaml`
- `kubernetes/application/service.yaml`

Le Deployment gère les réplicas du backend Go.

Le Service expose le backend dans le cluster Kubernetes avec un port
de service 80 dirigé vers le port 8080 des conteneurs.

### 3.3 PostgreSQL

Fichiers :

- `kubernetes/database/postgres-statefulset.yaml`
- `kubernetes/database/postgres-service.yaml`
- `kubernetes/database/postgres-headless-service.yaml`

Le StatefulSet gère le Pod PostgreSQL et son stockage persistant.

Le volumeClaimTemplates du StatefulSet permet la création du PVC
associé au Pod.

Les Services permettent respectivement l'accès au serveur PostgreSQL
et l'identification réseau stable du Pod.

Les identifiants PostgreSQL sont conservés dans un Secret Kubernetes.
Les valeurs sensibles ne sont pas stockées dans les manifestes Git.

## 4. Configuration de l'application Argo CD

L'application Argo CD est définie dans :

`gitops/application.yaml`

Cette ressource Kubernetes de type `Application` est installée dans
le namespace `argocd`.

Elle indique à Argo CD quel dépôt surveiller, quelle branche utiliser,
où trouver les manifestes et dans quel cluster les déployer.

### 4.1 Paramètres principaux

| Paramètre | Valeur actuelle | Signification |
|---|---|---|
| `metadata.name` | `cloud-native-platform` | Nom de l'application Argo CD. |
| `metadata.namespace` | `argocd` | Namespace de l'objet Application. |
| `spec.project` | `default` | Projet Argo CD utilisé. |
| `repoURL` | `https://github.com/devchakib-eng/cloud-native-platform.git` | Dépôt Git source. |
| `targetRevision` | `main` | Branche Git surveillée. |
| `path` | `kubernetes` | Répertoire contenant les manifestes. |
| `recurse` | `true` | Recherche les manifestes dans les sous-répertoires. |
| `destination.server` | `https://kubernetes.default.svc` | API du cluster Kubernetes local à Argo CD. |
| `destination.namespace` | `cloud-platform` | Namespace de destination par défaut. |
| `Prune` | `false` | Désactive le pruning automatique des ressources absentes de Git. |

### 4.2 Synchronisation automatique

La synchronisation automatique est maintenant activée dans l'objet
Argo CD Application grâce à la configuration suivante :

```yaml
syncPolicy:
  automated: {}
  syncOptions:
    - Prune=false
```

Cela signifie :

1. Argo CD vérifie périodiquement le dépôt Git configuré.
2. Il détecte les nouveaux changements sur la branche `main`.
3. Le Repo Server récupère le contenu du dépôt et génère les manifestes Kubernetes.
4. L'Application Controller compare l'état désiré dans Git avec l'état réel du cluster.
5. Si l'application est `OutOfSync`, la politique `automated` autorise
   Argo CD à déclencher automatiquement la synchronisation.
6. Kubernetes reçoit les modifications et ses contrôleurs réconcilient
   les ressources.

Aucune commande `argocd app sync` n'est nécessaire pour ce fonctionnement.

La détection périodique est le mécanisme utilisé dans notre configuration.
Un webhook GitHub pourrait également accélérer la notification des changements,
mais aucun webhook n'a été configuré dans ce projet.

L'option `Prune=false` reste active : l'activation de la synchronisation
automatique ne signifie donc pas que les ressources absentes de Git
seront automatiquement supprimées.

Le paramètre `selfHeal` n'est pas activé. La synchronisation automatique
est ici déclenchée par les changements détectés dans Git, et non par
une modification manuelle de l'état du cluster.

### 4.3 Protection contre le pruning

L'option `Prune=false` désactive la suppression automatique des ressources
gérées qui ne sont plus présentes dans les manifestes Git.

Cette option apporte une protection contre certaines suppressions
accidentelles.

Elle ne protège cependant pas contre toutes les modifications
ou suppressions possibles des ressources.

### 4.4 Intégration CI/CD avec GitHub Actions et GHCR

Le projet intègre un pipeline CI/CD basé sur GitHub Actions et
GitHub Container Registry (GHCR).

L'objectif est d'automatiser la validation du backend Go, la construction
et la publication de son image Docker, puis la mise à jour du manifeste
Kubernetes utilisé par Argo CD.

Le workflow est défini dans :

`.github/workflows/ci.yaml`

Il est déclenché lorsqu'un commit est poussé sur la branche `main`
ou lorsqu'une Pull Request cible cette branche.

#### 4.4.1 Validation du backend

Le premier job, `backend-tests`, exécute les opérations suivantes :

1. Récupération du dépôt avec `actions/checkout`.
2. Installation de la version Go définie dans le workflow.
3. Démarrage d'un service PostgreSQL 16 pour les tests d'intégration.
4. Exécution de la migration SQL nécessaire aux tests.
5. Exécution des tests unitaires avec `go test -v ./...`.
6. Exécution des tests d'intégration avec `go test -tags=integration -v ./...`.
7. Compilation du backend avec `go build -v ./...`.

Le job suivant dépend du succès de cette première étape grâce à la directive
`needs: backend-tests`.

Ainsi, une image Docker n'est construite que si les vérifications du backend
réussissent.

#### 4.4.2 Construction et publication de l'image Docker

Le job `docker` utilise Docker Buildx et l'action
`docker/build-push-action`.

L'image est construite à partir du contexte :

`application/backend-go`

Lors d'un push sur `main`, elle est publiée dans GitHub Container Registry
(GHCR) avec deux tags :

- `latest` : tag mutable désignant la dernière image publiée par ce workflow.
- Le SHA complet du commit Git : identifiant précis de la version source
  utilisée pour construire l'image.

Exemple de référence d'image :

`ghcr.io/devchakib-eng/cloud-native-platform:SHA_DU_COMMIT`

L'authentification à GHCR utilise le secret automatique `GITHUB_TOKEN`
fourni par GitHub Actions.

Le job dispose des permissions nécessaires :

- `contents: write` pour pouvoir pousser le commit GitOps dans le dépôt.
- `packages: write` pour publier les images dans GHCR.

Lors d'une Pull Request, l'image est construite, mais elle n'est pas publiée.
La publication et la mise à jour du manifeste sont réservées aux événements
`push` sur la branche `main`.

#### 4.4.3 Mise à jour automatique du manifeste Kubernetes

Après la publication de l'image, le workflow met à jour :

`kubernetes/application/deployment.yaml`

La nouvelle valeur du champ `image` utilise le SHA du commit ayant déclenché
le workflow.

Le workflow effectue ensuite les opérations suivantes :

1. Configure l'identité Git du compte `github-actions[bot]`.
2. Ajoute le manifeste modifié à l'index Git.
3. Vérifie si le manifeste contient réellement une modification.
4. Crée un commit GitOps si nécessaire.
5. Pousse ce commit sur la branche `main`.

Le commit généré par le workflow conserve ainsi une trace Git de la mise
à jour de la référence de l'image.

Cette étape permet de séparer deux changements :

- Le commit source qui déclenche la construction de l'image.
- Le commit GitOps qui modifie le tag de l'image dans le manifeste Kubernetes.

Le push automatique utilise `GITHUB_TOKEN`. Dans ce fonctionnement,
les événements `push` générés par ce jeton ne déclenchent normalement pas
une nouvelle exécution du workflow. Cela évite une boucle dans laquelle
chaque mise à jour du manifeste relancerait le pipeline.

#### 4.4.4 Déploiement par Argo CD

Une fois le manifeste mis à jour dans GitHub, Argo CD détecte le nouveau
commit sur la branche `main`.

Comme la synchronisation automatique est activée, Argo CD applique
la nouvelle référence d'image au Deployment.

Kubernetes effectue alors un nouveau rollout :

1. Le Deployment Controller constate que le modèle des Pods a changé.
2. Un nouveau ReplicaSet est créé pour la nouvelle version.
3. Les nouveaux Pods utilisent la nouvelle image.
4. Le kubelet demande à containerd de récupérer l'image si nécessaire
   et de démarrer les conteneurs.
5. Kubernetes vérifie progressivement la disponibilité des nouveaux Pods.
6. Le Deployment progresse jusqu'à ce que le rollout soit terminé.

Le résultat attendu est un Deployment utilisant l'image correspondant
au commit source.

#### 4.4.5 Vue d'ensemble du pipeline

```mermaid
flowchart TD
    DEV["Développeur"]
    GIT["GitHub - Branche main"]
    CI["GitHub Actions - Backend tests"]
    BUILD["Construction de l'image Docker"]
    GHCR["GitHub Container Registry"]
    UPDATE["Mise à jour de deployment.yaml"]
    COMMIT["Commit GitOps automatique"]
    ARGO["Argo CD - Auto-Sync"]
    API["Kubernetes API Server"]
    ROLLOUT["Deployment Rollout"]
    PODS["Nouveaux Pods backend"]

    DEV -->|"git push"| GIT
    GIT --> CI
    CI -->|"Tests réussis"| BUILD
    BUILD -->|"Publication"| GHCR
    GHCR --> UPDATE
    UPDATE --> COMMIT
    COMMIT -->|"git push"| GIT
    GIT -->|"Détection du changement"| ARGO
    ARGO --> API
    API --> ROLLOUT
    ROLLOUT --> PODS
```

Le pipeline relie ainsi l'intégration continue à la livraison continue
déclarative : GitHub Actions valide et publie l'application, puis met à jour
Git, tandis qu'Argo CD assure la synchronisation avec Kubernetes.

#### 4.4.6 Résultat du test CI/CD

Le pipeline CI/CD a été exécuté avec succès sur GitHub Actions.

Le test a validé les étapes suivantes :

1. Le commit `5c36668` a déclenché le workflow `Backend CI`.
2. Le job `Backend tests` a terminé avec succès.
3. Le job `Build and publish Docker image` a construit et publié l'image
   dans GHCR.
4. Le workflow a mis à jour le manifeste
   `kubernetes/application/deployment.yaml`.
5. Un commit GitOps distinct, `362033e`, a été créé et poussé automatiquement
   sur la branche `main`.
6. Argo CD a détecté cette modification et a synchronisé le Deployment.
7. Kubernetes a effectué le rollout de la nouvelle version.

Référence de l'image publiée et déployée :

`ghcr.io/devchakib-eng/cloud-native-platform:5c3668604e4c55acaa9918a58700860e4479173`

Résultats observés :

| Vérification | Résultat |
|---|---|
| Workflow GitHub Actions | Success |
| Tests backend | Success |
| Construction et publication GHCR | Success |
| Mise à jour du manifeste GitOps | Success |
| Commit source | `5c36668` |
| Commit GitOps automatique | `362033e` |
| État Argo CD | `Synced` |
| Santé Argo CD | `Healthy` |
| Rollout Kubernetes | Successfully rolled out |
| Pods backend | 4 Running et Ready |

Ce test valide l'intégration entre GitHub Actions, GHCR, Git,
Argo CD et Kubernetes.

Il valide le déclenchement du pipeline et la mise à jour automatique
de la référence d'image. Un test supplémentaire avec une modification
fonctionnelle du code Go permettra de vérifier également ce scénario
de bout en bout.

## 5. Fonctionnement détaillé du cycle GitOps

Cette section décrit le premier cycle GitOps testé manuellement,
avant l'activation de la synchronisation automatique.

Depuis l'activation de l'Auto-Sync (section 4.2), Argo CD peut effectuer
cette synchronisation sans intervention manuelle lorsqu'un changement
est détecté dans Git.

Prenons un exemple réel de notre projet : modifier le nombre de réplicas
du backend de 2 à 3.

### Étape 1 — Modification locale

Le développeur modifie :

`kubernetes/application/deployment.yaml`

Exemple :

```yaml
spec:
  replicas: 3
```

Cette valeur représente l'état désiré.

Elle indique à Kubernetes que le Deployment doit maintenir trois réplicas
du backend.

À ce stade, seul le fichier local est modifié.

Le cluster Kubernetes n'a encore reçu aucun changement.

### Étape 2 — Vérification de la modification

Commande :

```bash
git --no-pager diff -- kubernetes/application/deployment.yaml
```

Git compare le contenu du fichier de travail avec le contenu de l'index
Git.

Cette commande affiche les modifications qui ne sont pas encore ajoutées
à l'index avec `git add`.

Elle permet de vérifier précisément les lignes modifiées.

### Étape 3 — Enregistrement dans Git

Commandes :

```bash
git add kubernetes/application/deployment.yaml

git commit -m "feat(kubernetes): scale backend to three replicas"
```

`git add` place la modification dans l'index Git.

`git commit` crée un nouvel objet commit contenant l'état enregistré
des fichiers sélectionnés.

La modification est maintenant enregistrée dans l'historique local.

### Étape 4 — Publication sur GitHub

Commande :

```bash
git push origin main
```

Git envoie les nouveaux commits vers le dépôt distant GitHub.

La branche `main` du dépôt distant contient maintenant le manifeste
avec `replicas: 3`.

Le cluster Kubernetes n'a toujours pas été modifié.

### Étape 5 — Détection par Argo CD

Argo CD vérifie périodiquement l'état du dépôt.

Le Repo Server récupère les informations du dépôt et prépare les
manifestes Kubernetes à partir du chemin configuré.

L'Application Controller utilise ces manifestes pour calculer
l'état désiré et le comparer aux ressources réellement présentes
dans le cluster.

Dans notre exemple :

| Élément | Valeur |
|---|---|
| État désiré dans Git | 3 réplicas |
| État réel initial | 2 réplicas |

Les deux états sont différents.

Argo CD affiche alors :

`OutOfSync`

Cet état signifie que les ressources du cluster ne correspondent pas
aux manifestes actuellement récupérés depuis Git.

### Étape 6 — Synchronisation manuelle

Dans notre premier test, la synchronisation était manuelle.

Commande :

```bash
~/.local/bin/argocd app sync cloud-native-platform
```

Cette commande demande à Argo CD de synchroniser l'application.

Argo CD prépare les opérations nécessaires et applique les modifications
via l'API Kubernetes.

Le Deployment reçoit alors la nouvelle valeur :

```yaml
spec:
  replicas: 3
```

Depuis l'activation de l'Auto-Sync, cette commande n'est plus nécessaire
lorsqu'un changement est détecté dans Git.

### Étape 7 — Réconciliation par Kubernetes

Une fois le Deployment mis à jour, les contrôleurs Kubernetes prennent
le relais.

Le déroulement est le suivant :

1. L'API Server enregistre la nouvelle spécification du Deployment.
2. Le Deployment Controller constate que trois réplicas sont demandés.
3. Il veille à ce que le ReplicaSet associé reflète ce nombre.
4. Le ReplicaSet Controller crée le Pod supplémentaire.
5. Le Scheduler sélectionne un nœud disponible.
6. Le kubelet du nœud sélectionné prend en charge le Pod.
7. Le kubelet demande à containerd de démarrer le conteneur.
8. Kubernetes observe l'état du Pod jusqu'à ce qu'il devienne Ready.

Argo CD observe ensuite que l'état réel correspond à l'état désiré.

## 6. Comprendre les états Argo CD

Deux états importants permettent de suivre une application.

### 6.1 État de synchronisation

| État | Signification |
|---|---|
| `Synced` | Les ressources gérées correspondent aux manifestes désirés. |
| `OutOfSync` | Une différence existe entre l'état désiré et l'état réel. |

### 6.2 État de santé

| État | Signification |
|---|---|
| `Healthy` | Les ressources évaluées sont considérées en bonne santé. |
| `Progressing` | Une ressource est encore en cours de progression. |
| `Degraded` | Une ressource est considérée comme dégradée. |
| `Missing` | Une ressource attendue est absente. |

Il est important de distinguer ces deux notions :

- `Synced` indique la conformité avec Git.
- `Healthy` indique l'état de santé évalué par Argo CD.

Une application peut donc être `Synced` sans être `Healthy`.

## 7. Vérification opérationnelle

### 7.1 Vérifier l'application Argo CD

```bash
~/.local/bin/argocd app get cloud-native-platform
```

Cette commande affiche notamment :

- Le dépôt Git source.
- La branche surveillée.
- Le chemin des manifestes.
- Le namespace de destination.
- L'état de synchronisation.
- L'état de santé.
- Les ressources gérées.

### 7.2 Vérifier les différences

```bash
~/.local/bin/argocd app diff cloud-native-platform
```

Cette commande affiche les différences entre les manifestes désirés
et les ressources présentes dans le cluster.

### 7.3 Vérifier le Deployment

```bash
kubectl get deployment cloud-native-platform -n cloud-platform
```

La colonne `READY` permet de vérifier le nombre de réplicas disponibles
par rapport au nombre demandé.

Exemple attendu :

```text
NAME                    READY   UP-TO-DATE   AVAILABLE
cloud-native-platform   3/3     3             3
```

### 7.4 Vérifier les Pods

```bash
kubectl get pods -n cloud-platform \
  -l app=cloud-native-platform \
  -o wide
```

Cette commande permet de vérifier :

- Le nombre de Pods.
- Leur état.
- Leur disponibilité.
- Le nœud Kubernetes sur lequel ils s'exécutent.

## 8. Résultats des tests GitOps et CI/CD

### 8.1 Premier test : synchronisation manuelle

Le premier test complet de modification et de synchronisation
a été réalisé avec succès.

Résultat observé :

| Vérification | Résultat |
|---|---|
| Réplicas initiaux | 2 |
| Réplicas déclarés dans Git | 3 |
| Commit | `8226e5f` |
| Détection Argo CD | `OutOfSync` |
| Synchronisation | Manuelle |
| Réplicas disponibles après synchronisation | 3 |
| Pods backend | 3 Running et Ready |
| État final Argo CD | `Synced` |
| Santé finale Argo CD | `Healthy` |

Ce test valide le fonctionnement du cycle GitOps entre GitHub, Argo CD
et Kubernetes.

### 8.2 Deuxième test : synchronisation automatique

Un deuxième test a été réalisé afin de vérifier le fonctionnement
de la synchronisation automatique d'Argo CD.

L'objectif était de passer le Deployment backend de 3 à 4 réplicas
en modifiant uniquement le manifeste versionné dans Git.

Déroulement du test :

1. Modification de `kubernetes/application/deployment.yaml` :
   `replicas: 3` devient `replicas: 4`.
2. Création du commit `a32b402`.
3. Publication du commit sur la branche `main` de GitHub.
4. Détection du nouveau commit par Argo CD.
5. Synchronisation automatique, sans exécution de `argocd app sync`.
6. Création du quatrième Pod par Kubernetes.

Résultat observé :

| Vérification | Résultat |
|---|---|
| Réplicas initiaux | 3 |
| Réplicas déclarés dans Git | 4 |
| Commit | `a32b402` |
| Synchronisation manuelle | Aucune |
| État final Argo CD | `Synced` |
| Dernière opération observée | `Succeeded` |
| Réplicas disponibles | 4 |
| Pods backend | 4 Running et Ready |

La vérification du Deployment a retourné `4/4` réplicas prêts,
`4` réplicas à jour et `4` réplicas disponibles.

Ce test confirme le fonctionnement de la synchronisation automatique
entre GitHub, Argo CD et Kubernetes.

### 8.3 Troisième test : intégration CI/CD

Un troisième test a été réalisé afin de valider l'intégration entre
GitHub Actions, GHCR, Git, Argo CD et Kubernetes.

Déroulement du test :

1. Publication du commit source `5c36668` sur la branche `main`.
2. Déclenchement du workflow `Backend CI`.
3. Exécution réussie du job `Backend tests`.
4. Construction et publication de l'image Docker dans GHCR.
5. Mise à jour automatique du manifeste `deployment.yaml`.
6. Création du commit GitOps `362033e` par GitHub Actions.
7. Détection du nouveau commit par Argo CD.
8. Synchronisation automatique du Deployment.
9. Déploiement de la nouvelle référence d'image dans Kubernetes.

Référence de l'image utilisée :

`ghcr.io/devchakib-eng/cloud-native-platform:5c3668604e4c55acaa9918a58700860e4479173`

Résultat observé :

| Vérification | Résultat |
|---|---|
| Workflow GitHub Actions | Success |
| Job Backend tests | Success |
| Construction et publication de l'image | Success |
| Mise à jour du manifeste GitOps | Success |
| Commit source | `5c36668` |
| Commit GitOps automatique | `362033e` |
| État Argo CD | `Synced` |
| Santé Argo CD | `Healthy` |
| Rollout Kubernetes | Successfully rolled out |
| Pods backend | 4 Running et Ready |
| Redémarrages des Pods observés | 0 |

La vérification du Deployment a confirmé que les quatre réplicas
étaient disponibles.

Ce test valide le fonctionnement de la chaîne automatisée entre
la validation du backend, la publication de l'image, la mise à jour
du manifeste GitOps et le déploiement dans Kubernetes.

Il est important de préciser que ce test a utilisé le commit qui
introduisait le workflow CI/CD. Le pipeline a bien construit et déployé
l'image correspondant à ce commit, mais une modification fonctionnelle
du code Go reste à tester dans un prochain scénario de bout en bout.

## 9. Sécurité et limites actuelles

Quelques précautions sont appliquées dans le projet :

- Les identifiants PostgreSQL ne sont pas versionnés dans Git.
- Les manifestes Kubernetes sont versionnés afin de conserver
  un historique des changements.
- La synchronisation automatique est activée.
- Le pruning automatique reste désactivé (`Prune=false`).
- Le self-heal n'est pas activé.
- Le workflow GitHub Actions utilise `GITHUB_TOKEN` pour publier
  les images et mettre à jour le dépôt.
- Les permissions du workflow sont définies au niveau des jobs
  afin de limiter les droits nécessaires.
- Le fichier `gitops/application.yaml` définit l'application Argo CD,
  mais l'application surveille actuellement le répertoire `kubernetes/`.

Cette dernière distinction est importante : le manifeste de configuration
d'Argo CD est séparé des ressources applicatives qu'il synchronise.

Le pipeline CI/CD automatise la construction et la publication des images,
mais ne remplace pas la gestion déclarative des ressources Kubernetes
par Argo CD.

## 10. Évolutions envisagées

Les évolutions suivantes pourront être étudiées dans les prochaines
étapes du projet :

- Intégrer officiellement `gitops/application.yaml` dans le dépôt GitOps
  surveillé par Argo CD.
- Ajouter des contrôles de sécurité pour les manifestes Kubernetes.
- Réaliser un test de bout en bout après une modification fonctionnelle
  du code Go.
- Étudier l'utilisation de webhooks GitHub pour accélérer la détection
  des changements par Argo CD.
- Documenter les procédures d'installation et de reprise après incident.

Ces éléments représentent des améliorations futures et ne sont pas
présentés comme déjà opérationnels.