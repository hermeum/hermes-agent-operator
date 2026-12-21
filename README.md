# hermes-agent-operator

<p align="center"><img alt="Hermes Gopher" src="./img/hermes-agent-gopher.png" width="300" height="300"/>

</p>

Self-hosting [Hermes agent](https://github.com/nousresearch/hermes-agent) on Kubernetes in a declarative, reproducible manner.

> **Note:** If you need a platform to manage Hermes agents for your team, check out [Hermeum](https://github.com/hermeum/hermeum) — it's built on this operator and adds a dashboard, templates, and shared credentials.

## Why

Hermes agent is a powerful tool for automating tasks — but it is designed for personal use. Running it across a team is difficult: configurations drift, skills go out of sync, and there is no shared source of truth for what each agent does or what it has access to.

`hermes-agent-operator` solves this by managing Hermes agents as Kubernetes custom resources. You declare the full state of an agent — its config, workspace files, skills, crons, and bundles — in a single manifest. The operator keeps the running agent in sync with that declaration. 

## Quick Start

**Prerequisites:** a Kubernetes cluster and Helm v3.

### 1. Install the operator

```sh
helm upgrade hermes-agent-operator oci://ghcr.io/hermeum/charts/hermes-agent-operator \
  --install --namespace hermes-agent --create-namespace
```

### 2. Create a secret with your API key

```sh
kubectl create secret generic my-hermes-secret \
  --from-literal=ANTHROPIC_API_KEY=sk-ant-...
```

### 3. Deploy a HermesAgent

```sh
kubectl apply --server-side -f - <<EOF
apiVersion: agents.hermeum.app/v1alpha1
kind: HermesAgent
metadata:
  name: my-agent
spec:
  hermes:
    config:
      raw:
        model:
          provider: anthropic
          default: claude-sonnet-4-6
    envFrom:
      - secretRef:
          name: my-hermes-secret
EOF
```

### 4. Verify

```sh
kubectl get hermesagent my-agent
kubectl get pods -l app.kubernetes.io/instance=my-agent
```

## Create a HermesAgent with the Skill

The `hermes-agent-operator` skill lets a running Hermes agent scaffold and apply `HermesAgent` manifests on your behalf. Install it once into your Hermes agent:

```sh
hermes skills install hermeum/hermes-agent-operator/skills/hermes-agent-operator
```

Then run the `/hermes-agent-operator` skill to create a custom resource.

## Configuration

- [`hermes.config`](#hermesconfig)
- [`hermes.storage`](#hermesstorage)
- [`hermes.workspace`](#hermesworkspace)
- [`hermes.packages`](#hermespackages)
- [`hermes.plugins`](#hermesplugins)
- [`hermes.skills`](#hermesskills)
- [`hermes.crons`](#hermescrons)
- [`hermes.bundles`](#hermesbundles)
- [`hermes.env` / `hermes.envFrom`](#hermesenv--hermesenvfrom)
- [`hermes.resources`](#hermesresources)
- [`hermes.image`](#hermesimage)
- [`hermes.initChownData`](#hermesinit​chowndata)
- [`hermes.initScripts`](#hermesinitscripts)
- [`hermes.profiles`](#hermesprofiles)
- [`searxng`](#searxng)
- [`camofox`](#camofox)
- [`egress`](#egress)
- [`security.rbac`](#securityrbac)
- [`security.networkPolicy`](#securitynetworkpolicy)
- [`networking.service`](#networkingservice)
- [`networking.ingress`](#networkingingress)
- [`extraInitVolumeMounts`](#extrainitvolumemounts)
- [`suspend`](#suspend)
- [`automountServiceAccountToken`](#automountserviceaccounttoken)
- [`hostUsers`](#hostusers)
- [`podAnnotations`](#podannotations)
- [`podLabels`](#podlabels)
- [`priorityClassName`](#priorityclassname)
- [`runtimeClassName`](#runtimeclassname)

### `hermes.config`

Configure the Hermes agent runtime. `raw`, `configMapRef`, `apiServer`, and `webhook` can be used independently or together, except that `raw` and `configMapRef` are mutually exclusive.

#### `raw`

Pass a verbatim `config.yml` as free-form YAML. Anything valid in a Hermes config file is accepted here.

```yaml
hermes:
  config:
    raw:                           # optional; omit if no custom config.yml is needed
      model:
        provider: anthropic
        default: claude-sonnet-4-6
```

#### `configMapRef`

Read the same `config.yml` from a `ConfigMap` in the agent's namespace instead of holding it inline. Use this to keep a long config out of the `HermesAgent`, to generate it with a `kustomize` `configMapGenerator`, or to let a different pipeline own the config's lifecycle.

```yaml
hermes:
  config:
    configMapRef:
      name: my-agent-config        # required; `ConfigMap` in the agent's namespace
      key: config.yaml             # optional; defaults to "config.yaml"
```

```sh
kubectl create configmap my-agent-config --from-file=config.yaml=./config.yaml
```

The referenced document is treated exactly as `raw` is: the operator applies the same defaults to it (`web.search_backend` for SearXNG, `gateway.multiplex_profiles` for profiles) and copies the result into its own bootstrap `ConfigMap`. A change to the referenced `ConfigMap` reconciles the agent and restarts the `Pod`, because the init containers read the config only at start.

> **Note:** Reconciliation fails, with the reason on the `Ready` condition, while the `ConfigMap` or the key is missing, or when `raw` is set as well. `raw` is free-form, so the API server cannot reject that pair at admission time.

The same field is available per profile. See [`hermes.profiles`](#hermesprofiles).

#### `apiServer`

Enable the built-in gateway API. The operator always generates a Kubernetes Secret named `<agent-name>-hermes` containing a random `API_SERVER_KEY`. When `enabled: true`, the operator sets `API_SERVER_ENABLED=true`, `API_SERVER_PORT`, and injects the key into the agent container automatically.

```yaml
hermes:
  config:
    apiServer:                     # optional; omit to disable the gateway API
      enabled: true
      port: 8642                   # optional; defaults to 8642. 
      corsOrigins:                 # optional; browser origins allowed to call the API server
        - https://app.example.com  # (sets API_SERVER_CORS_ORIGINS). CORS stays disabled when empty
```

To use your own API key instead of the operator-generated one, set `API_SERVER_KEY` via `hermes.workspace.dotEnv` (your value overrides the operator-generated one):

```yaml
hermes:
  workspace:
    dotEnv:
      secretRef:
        name: my-api-server-key     # Secret with key API_SERVER_KEY=sk-...
```

#### `webhook`

Enable the webhook ingress. When `enabled: true`, the operator sets `WEBHOOK_ENABLED=true` and injects a `WEBHOOK_SECRET` (the HMAC secret) into the agent container. By default the secret is generated once and stored in the operator-managed `<agent-name>-hermes` Secret, then preserved across reconciles so it is not rotated.

```yaml
hermes:
  config:
    webhook:                       # optional; omit to disable the webhook ingress
      enabled: true
      port: 8644                   # optional; defaults to 8644. 
```

To use your own HMAC secret instead of the operator-generated one — e.g. to share a known value with external webhook senders, or to set `INSECURE_NO_AUTH` for testing — set `WEBHOOK_SECRET` via `hermes.workspace.dotEnv` (your value overrides the operator-generated one):

```yaml
hermes:
  workspace:
    dotEnv:
      secretRef:
        name: my-webhook-secret    # Secret with key WEBHOOK_SECRET=<your-hmac-value>
```

[↑ Back to Configuration](#configuration)

### `hermes.storage`

#### `persistence`

Persistent volume for agent data at `/opt/data`. Without persistence, data is lost on pod restart.

```yaml
hermes:
  storage:
    persistence:
      enabled: true
      size: 10Gi                   # optional; defaults to 10Gi
      storageClassName: standard   # optional; omit to use the cluster default StorageClass
      existingClaim: my-pvc        # optional; omit to provision a new PVC automatically
      existingSnapshot: my-snap    # optional; see `persistence.existingSnapshot` below
```

Mount the agent data volume as a PVC restored from a [VolumeSnapshot](#snapshot), instead of provisioning a new empty PVC.

```yaml
hermes:
  storage:
    persistence:
      existingSnapshot: hermes-data-my-agent-0-20260909030000  # must exist in this namespace and be ReadyToUse
      storageClassName: standard   # optional; selects the restored PVC's class (omit for cluster default)
```

The snapshot must be `ReadyToUse`; otherwise a `RestoreFailed` condition is surfaced and the agent is left untouched. The operator provisions `<snapshot>-restore` (sized from the snapshot's `restoreSize`; `enabled`/`size` are ignored) while the agent keeps running, then deletes the StatefulSet once (its `volumeClaimTemplate` is immutable) so the restored volume mounts. Later changes — pointing at another snapshot, or reverting to an earlier one — are plain rolling updates. Snapshots are never deleted; the previous volume is left for you to clean up.

#### `snapshot`

Periodic CSI volume snapshots of the agent data PVC — the only state in the deployment that cannot be reproduced (sessions, skills, memories, `.env` history).

> **Prerequisites:** your StorageClass must be backed by a CSI driver with snapshot support, and the cluster must run the [snapshot-controller](https://github.com/kubernetes-csi/external-snapshotter#installation) (VolumeSnapshot CRDs + controller from `kubernetes-csi/external-snapshotter`). Without it, the operator surfaces a `SnapshotUnsupported` condition instead of failing silently.

```yaml
hermes:
  storage:
    snapshot:                      # optional; omit to disable snapshots
      enabled: true
      schedule: "0 3 * * *"        # required when enabled; standard cron expression
      retention: 3                 # optional; keep newest N snapshots, defaults to 3
      volumeSnapshotClassName: my-class  # optional; omit to use the cluster default
```

Retained snapshots are listed in `status.snapshot`:

```sh
kubectl get hermesagent my-agent -o jsonpath='{.status.snapshot}'
```

To list the VolumeSnapshot objects of an agent directly:

```sh
kubectl get volumesnapshots -l agents.hermeum.app/agent=my-agent
```

Restore back into the agent with [`persistence.existingSnapshot`](#persistenceexistingsnapshot).

[↑ Back to Configuration](#configuration)

### `hermes.workspace`

Seed files and secrets into the agent's home directory before startup.

#### `files`

Seed files into the agent's home directory. Keys are relative paths; use `/` as a separator for subdirectories.

```yaml
hermes:
  workspace:
    files:                         # optional; omit if no files need to be seeded
      SOUL.md: |
        You are a pragmatic senior engineer.
      skills/custom/SKILL.md: |   # subdirectory path — operator creates parent dirs automatically
        # My Custom Skill
        ...
```

#### `dotEnv`

Generate a `$HERMES_HOME/.env` file from Kubernetes ConfigMaps and/or Secrets. Each key in the referenced object(s) becomes a `KEY=VALUE` line in the file. Useful for tools that read `.env` files at startup.

At least one of `configMapRefs`/`secretRefs` must be set; both may be set at once, and each list may contain multiple entries (up to 64 per list).

```yaml
hermes:
  workspace:
    dotEnv:                        # optional; omit if no .env file is needed
      configMapRefs:               # non-secret values
        - name: my-env-configmap
        - name: my-other-configmap
      secretRefs:                  # secret values
        - name: my-env-secret
        - name: my-api-keys
```

**Precedence on key collision** (last-wins):

1. `configMapRefs` entries, in list order
2. `secretRefs` entries, in list order

Secrets override ConfigMaps, and later entries override earlier ones.

> **Note:** The singular `configMapRef`/`secretRef` forms are still accepted for compatibility but are deprecated; they will be removed in the v1 type. They take the lowest precedence: ConfigMap first, then Secret, then the plural lists above.

[↑ Back to Configuration](#configuration)

### `hermes.packages`

Pre-install language packages before the agent starts. Each sub-key corresponds to a package manager (`pip`, `npm`). Packages are installed via init containers and stored on the persistent volume, so they survive pod restarts.

Removing a package from any list wipes and reinstalls the remaining set on the next reconcile, so the installed state always matches the declaration.

#### `pip`

Installs Python packages via `uv pip install`. `install` entries are [pip specifiers](https://pip.pypa.io/en/stable/reference/requirement-specifiers/) — bare name, version-pinned, or extras. `extraArgs` are appended verbatim to the `uv pip install` command, useful for custom index URLs or other flags.

Packages are installed into `$HERMES_HOME/.python-packages` and made available via `PYTHONPATH`.

```yaml
hermes:
  packages:
    pip:                           # optional
      install:                     # pip specifiers to install
        - requests
        - pandas==2.1.0
        - "beautifulsoup4[lxml]"
      extraArgs:                   # optional; extra flags passed to `uv pip install`
        - "--index-url=https://my-private-index.example.com/simple"
        - "--extra-index-url=https://pypi.org/simple"
```

Installed binaries land in `$HERMES_HOME/.python-packages/bin`. To add them to `PATH` for shell-based tools, seed a `.bashrc` via `hermes.workspace`:

```yaml
hermes:
  packages:
    pip:
      install:
        - requests
  workspace:
    files:
      home/.bashrc: |
        export PATH="$HERMES_HOME/.python-packages/bin:$PATH"
```

> **Note:** These packages are available to Python code run *by* the agent (tool execution, scripts, etc.). They do not affect the Hermes agent process itself, which uses its own virtual environment at `/opt/hermes/.venv`.

#### `npm`

Installs npm packages via `npm install -g --prefix`. `install` entries are standard npm package specifiers — bare name, scoped (`@scope/name`), or version-pinned (`pkg@^1.0.0`).

Packages are installed into `$HERMES_HOME/.npm-packages` and made available via `NODE_PATH`.

```yaml
hermes:
  packages:
    npm:                           # optional
      install:                     # npm package specifiers to install
        - "@anthropic-ai/sdk"
        - "@anthropic-ai/mcp-server-puppeteer"
        - "typescript@^5.0.0"
```

Installed binaries land in `$HERMES_HOME/.npm-packages/bin`. To add them to `PATH` for shell-based tools, seed a `.bashrc` via `hermes.workspace`:

```yaml
hermes:
  packages:
    npm:
      install:
        - typescript
  workspace:
    files:
      home/.bashrc: |
        export PATH="$HERMES_HOME/.npm-packages/bin:$PATH"
```

[↑ Back to Configuration](#configuration)

### `hermes.plugins`

Install Hermes plugins at startup. Use `owner/repo` shorthand or a full Git URL.

```yaml
hermes:
  plugins:                         # optional; omit if no plugins are needed
    - identifier: hermes-agent/plugin-stocks  # required; owner/repo or full Git URL
      enable: true                 # optional; defaults to true (auto-enable after install)
      ref: a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0  # optional; 40-char Git commit SHA to pin an immutable plugin revision
```

To install through a TLS-intercepting proxy, see [`extraInitVolumeMounts`](#extrainitvolumemounts).

[↑ Back to Configuration](#configuration)

### `hermes.skills`

Install skills via `hermes skills install`. Skills are reconciled on every pod start.

```yaml
hermes:
  skills:                          # optional; omit if no skills are needed
    - identifier: official/finance/stocks  # required; skill path or HTTP(S) URL to a SKILL.md
      category: finance            # optional; category folder to install into
      name: stocks                 # optional; overrides the skill name from SKILL.md frontmatter
      force: false                 # optional; set true to install despite a blocked scan verdict
```

[↑ Back to Configuration](#configuration)

### `hermes.crons`

Schedule recurring prompts. Supported formats: `every Xh`, `every Xm`, or standard cron expressions.

```yaml
hermes:
  crons:                           # optional; omit if no scheduled jobs are needed
    - name: daily-standup          # required; human-friendly name and reconciliation key
      schedule: every 24h          # required; e.g. "every 2h", "30m", "0 9 * * *"
      prompt: Summarize yesterday's activity and suggest today's priorities  # optional
      deliver: slack               # optional; origin | local | telegram | discord | signal | platform:chat_id
      repeat: 1                    # optional; number of times to repeat the job
      skills:                      # optional; skills to attach to this job
        - stocks
      script: standup.sh           # optional; path under ~/.hermes/scripts/
      noAgent: false               # optional; true to run script and deliver stdout directly, skipping the LLM
      workdir: /home/hermes        # optional; absolute working directory for the job
      monitorScript: source.sh     # optional; monitor mode: script under ~/.hermes/scripts/ run each tick BEFORE the agent; unchanged output suppresses the agent run (mutually exclusive with monitorURL)
      monitorURL: https://example.com/status  # optional; monitor mode: http(s) URL fetched each tick instead of a script (mutually exclusive with monitorScript)
      model: gpt-5                 # optional; pin this job to a specific inference model
      provider: openrouter         # optional; inference provider paired with model (e.g. 'openrouter', 'nous')
      reasoningEffort: high        # optional; none, minimal, low, medium, high, xhigh, max, or ultra
      continuity: false            # optional; true to inject the job's previous output into each run's prompt
      profile: default             # optional; Hermes profile name to run under
```

[↑ Back to Configuration](#configuration)

### `hermes.bundles`

Define slash-command bundles that group related skills under a single name.

```yaml
hermes:
  bundles:                         # optional; omit if no bundles are needed
    - name: finance                # required; becomes the /slash command name
      description: Finance helpers # optional; shown in /help and bundle list
      skills:                      # optional; skill names to include
        - stocks
      instruction: Use these tools for financial queries  # optional; prepended to skill content
      force: false                 # optional; set true to overwrite an existing bundle with the same name
```

[↑ Back to Configuration](#configuration)

### `hermes.env` / `hermes.envFrom`

Inject environment variables directly or from existing ConfigMaps and Secrets.

```yaml
hermes:
  env:                             # optional; omit if no direct env vars are needed
    - name: TZ
      value: UTC
  envFrom:                         # optional; omit if no ConfigMap/Secret injection is needed
    - secretRef:
        name: my-api-keys
    - configMapRef:
        name: my-agent-config
```

[↑ Back to Configuration](#configuration)

### `hermes.resources`

CPU and memory for the agent container. Defaults: limits `2 CPU / 4Gi`, requests `500m / 1Gi`.

```yaml
hermes:
  resources:                       # optional; omit to use defaults
    limits:
      cpu: "2"
      memory: 4Gi
    requests:
      cpu: 500m
      memory: 1Gi
```

[↑ Back to Configuration](#configuration)

### `hermes.image`

Override the agent image used for the hermes-agent container and all init containers. Defaults to `nousresearch/hermes-agent:latest`.

The image is a full image reference string, so it accepts a tag:

```yaml
hermes:
  image: nousresearch/hermes-agent:v1.2.3    # optional; omit to use the default image
```

...or a digest, for an immutable reference:

```yaml
hermes:
  image: nousresearch/hermes-agent@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
```

A reference without a tag or digest (e.g. `nousresearch/hermes-agent`) uses the `latest` tag per Kubernetes image semantics.

> **Backward compatibility:** the deprecated object form is still accepted, but
> the operator logs a warning on each reconciliation, and the next API version
> will require `image` to be a plain string:
>
> ```yaml
> hermes:
>   image:
>     repository: nousresearch/hermes-agent
>     tag: latest
> ```
>
> Prefer the string form; it also works with [kustomize image overrides](https://kubectl.docs.kubernetes.io/references/kustomize/kustomization/images/).

[↑ Back to Configuration](#configuration)

### `hermes.initChownData`

Run an init container that sets `/opt/data` ownership to the hermes user (`10000:10000`). Useful when using an existing PVC whose data was written by a different user.

> **Note:** Because the container starts as root (see [FAQ](#faq)), running the `hermes` command inside the container will also change the ownership of files under `/opt/data` to the hermes user (`10000:10000`).

```yaml
hermes:
  initChownData: true              # optional; defaults to false
```

[↑ Back to Configuration](#configuration)

### `hermes.initScripts`

Run shell scripts in init containers before the agent starts. The operator automatically uses the hermes-agent image and wires up the environment variables (`HERMES_HOME`, `HOME`, and any `hermes.env` / `hermes.envFrom`), volume mounts, and security context.

Scripts run after all operator-managed init containers. 

```yaml
hermes:
  initScripts:                       # optional; omit if no custom init scripts are needed
    - name: install-gh               # required; must be unique within the pod
      script: |                      # required; executed via /bin/sh -ec
        mkdir -p $HERMES_HOME/.local/bin
        GH_VERSION=2.94.0
        curl -fsSL "https://github.com/cli/cli/releases/download/v${GH_VERSION}/gh_${GH_VERSION}_linux_amd64.tar.gz" \
          | tar -xz -C /tmp
        mv "/tmp/gh_${GH_VERSION}_linux_amd64/bin/gh" $HERMES_HOME/.local/bin/gh
        chmod +x $HERMES_HOME/.local/bin/gh
```

Use [`extraInitVolumeMounts`](#extrainitvolumemounts) to give these scripts extra volumes. Use `spec.initContainers` instead when you need a different image or fine-grained resource limits on the init step.

[↑ Back to Configuration](#configuration)

### `hermes.profiles`

Declare named Hermes profiles that are created and configured alongside the default profile. Each profile supports its own config, workspace files, .env, plugins, skills, bundles, and crons. All profiles share a single multiplexed gateway.

```yaml
hermes:
  profiles:
    coder:                             # profile name; key becomes the profile identifier
      clone: true                      # optional; clone config/.env/SOUL.md/skills from default at creation
      config:
        raw:                           # optional; raw config.yaml content (JSON-serialized)
          model: claude-sonnet-4-5
          # NOTE: apiServer and webhook are not supported here
        # or, mutually exclusive with raw, read it from a `ConfigMap`:
        # configMapRef:
        #   name: coder-config
        #   key: config.yaml           # optional; defaults to "config.yaml"
      workspace:
        dotEnv:                        # optional; write .env from a ConfigMap and/or Secret
          secretRef:
            name: coder-env-secret
        files:                         # optional; workspace files copied to the profile home dir
          SOUL.md: |
            You are a senior software engineer...
      plugins:                         # optional; same schema as hermes.plugins
        - identifier: owner/hermes-plugin-github
      skills:                          # optional; same schema as hermes.skills
        - identifier: https://example.com/skills/code-review.md
          name: code-review
      bundles:                         # optional; same schema as hermes.bundles
        - name: engineering
          skills: [code-review]
      crons:                           # optional; same schema as hermes.crons
        - name: daily-standup
          schedule: "0 9 * * 1-5"
          prompt: "Summarise yesterday's commits"
```

> **Tip:** Use `workspace.dotEnv` on each profile to load environment variables from a ConfigMap and/or Secret. This is the recommended way to isolate credentials and configuration (e.g. API keys, tokens) per profile without leaking them across profiles.

#### `distribution`

Install a profile from a [profile distribution](https://hermes-agent.nousresearch.com/docs/user-guide/profile-distributions): a git repository that ships a complete agent (`distribution.yaml`, `SOUL.md`, `config.yaml`, skills, and cron jobs).

```yaml
hermes:
  profiles:
    researcher:
      distribution:
        source: https://github.com/you/research-bot   # required; git URL, github.com/owner/repo, or a path in the container
        ref: v1.2.0                                   # optional; pin to a tag, branch, or commit SHA
        updateOnStart: true                           # optional; defaults to true, ignored when ref is set
        forceConfig: false                            # optional; let an update overwrite config.yaml, ignored when ref is set
        resumeCrons:                                  # optional; shipped cron jobs to resume
          - daily-digest
      workspace:
        dotEnv:                                       # supply the env vars the distribution requires
          secretRef:
            name: research-bot-env
```

Profile fields you declare are applied on top of the distribution; undeclared fields keep what it ships.

**Pinning.** With `ref` set, the operator clones that revision and re-installs only when `source` or `ref` changes, so a `Pod` restart never pulls a newer revision. Without `ref`, the profile follows the default branch and is updated on each `Pod` start (`hermes profile update`), keeping your data and (unless `forceConfig: true`) your `config.yaml`. Pin to a tag or commit SHA so the custom resource names the exact revision you run.

**Private repositories.** Set `gitCredentials`:

```yaml
        distribution:
          source: https://git.example.com/team/research-bot.git
          gitCredentials:
            secretRef:
              name: research-bot-git
            key: .git-credentials      # optional; defaults to ".git-credentials"
```

The `Secret` key holds a [git credential store](https://git-scm.com/docs/git-credential-store) file, one entry per line:

```sh
kubectl create secret generic research-bot-git \
  --from-literal=.git-credentials='https://oauth2:glpat-xxxxxxxx@git.example.com'
```

The `Secret` is mounted only into that profile's init container (not the agent container), so the running agent cannot read the token.

> **Note:** Distributions must be reachable over HTTPS (port 443); the [default `NetworkPolicy`](#securitynetworkpolicy) allows this unless `allowHTTPS` is `false`, and SSH (port 22) needs an `additionalEgress` rule. The default profile cannot come from a distribution; use [`hermes.config.configMapRef`](#configmapref) instead.

**Cron jobs.** A distribution's cron jobs arrive **paused**. Review them, then allowlist the ones to run:

```yaml
        distribution:
          source: https://github.com/you/research-bot
          resumeCrons:
            - daily-digest
            - arxiv-sweep
```

`resumeCrons` is desired state: removing a name pauses its job again at the next `Pod` start. A resumed job stays resumed after an update (only new jobs arrive paused). Jobs declared in `crons` are unaffected.

Each change to the allowlist records a `ResumedCronJob` or `PausedCronJob` `Event`, and `status.profiles` reports what the operator applied to each profile:

```sh
kubectl describe hermesagent my-agent
kubectl get hermesagent my-agent -o jsonpath='{.status.profiles}'
```

`status.profiles` reports the operator's declaration, not what the agent sees. For the agent's view, run `hermes -p researcher cron list`. The first reconcile after an upgrade to this version records a `ResumedCronJob` `Event` for each allowlisted job, because `status.profiles` starts empty.

[↑ Back to Configuration](#configuration)

### `searxng`

Optional sidecar that runs a local [SearXNG](https://github.com/searxng/searxng) instance, enabling the agent's `web_search` tool without an external API key. When enabled, the operator automatically injects `SEARXNG_URL` into the agent container and sets `web.search_backend: "searxng"` in the generated Hermes config (unless already set in `hermes.config.raw`):

```yaml
web:
  search_backend: "searxng"
```

```yaml
searxng:
  enabled: true                    # defaults to false; omit the entire block to disable
  image: searxng/searxng:latest    # optional; omit to use the default image (searxng/searxng:latest)
  resources:                       # optional; omit to use no resource constraints
    limits:
      cpu: 500m
      memory: 512Mi
    requests:
      cpu: 100m
      memory: 128Mi
  configFiles:                     # optional; files mounted at /etc/searxng
    settings.yml: |                # omit to use the operator default (enables JSON response format)
      use_default_settings: true
      search:
        formats:
          - html
          - json
  persistence:                     # optional; omit to use an emptyDir (state lost on restart)
    enabled: true
    size: 1Gi                      # optional; defaults to 1Gi
    storageClassName: standard     # optional; omit to use the cluster default StorageClass
    existingClaim: my-searxng-pvc  # optional; omit to provision a new PVC automatically
  env:                             # optional; additional env vars for the SearXNG container
    - name: UWSGI_WORKERS
      value: "4"
```

[↑ Back to Configuration](#configuration)

### `camofox`

Optional sidecar for browser automation via [Camofox](https://github.com/jo-inc/camofox-browser). When enabled, `CAMOFOX_URL` is automatically injected into the agent container.

```yaml
camofox:
  enabled: true                    # defaults to false; omit the entire block to disable
  image: ghcr.io/jo-inc/camofox-browser:latest    # optional; omit to use the default image
  resources:                       # optional; omit to use no resource constraints
    limits:
      cpu: "1"
      memory: 1Gi
    requests:
      cpu: 200m
      memory: 256Mi
  persistence:                     # optional; omit to use an emptyDir (browser state lost on restart)
    enabled: true
    size: 1Gi                      # optional; defaults to 1Gi
    storageClassName: standard     # optional; omit to use the cluster default StorageClass
    existingClaim: my-camofox-pvc  # optional; omit to provision a new PVC automatically
  env:                             # optional; additional env vars for the Camofox container
    - name: DISPLAY
      value: ":99"
```

### `egress`

Optional [iron-proxy](https://github.com/ironsh/iron-proxy) sidecar that keeps provider API keys out of the agent container and allowlists its outbound hosts. The agent holds opaque proxy tokens; only the sidecar holds the real keys and swaps them in on the way out. A token leaked from the agent is useless outside its pod.

```yaml
egress:
  enabled: true                    # defaults to false; omit the entire block to disable
  image: docker.io/ironsh/iron-proxy:0.49.0  # optional; defaults to this pinned release
  resources: {}                    # optional; compute resources for the iron-proxy container
  env:                             # optional; IRON_* overrides for the sidecar; overriding a listener can expose it outside the pod
    - name: IRON_LOG_LEVEL
      value: debug
  credentials:                     # optional; omit to run egress with no swapped credentials
    secretRef:
      name: llm-keys               # required; real keys by env var name, read by the sidecar only
  config:                          # optional; follows hermes-agent's `proxy` config
    tunnelPort: 9090               # optional; defaults to 9090 (plain-HTTP listener uses +1)
    upstreamDenyCidrs:             # optional; REPLACES the default deny list — omit to keep all 11 default ranges
      - 169.254.0.0/16
      - 10.0.0.0/8
    extraAllowedHosts:             # optional; hosts allowed on top of the bundled providers
      - api.github.com
      - "*.example.com"
    extraSecrets:                  # optional; extra or overriding credential swaps
      - name: API_TOKEN
        hosts: [api.example.com]
        matchHeaders: [Authorization]
  # ca:
  #   secretRef:
  #     name: egress-ca             # optional; kubernetes.io/tls CA (cert-manager isCA: true)
```

Every key of `credentials.secretRef` naming a provider hermes-agent knows (OpenRouter, OpenAI, Anthropic, Gemini/Google, Azure OpenAI, Groq, Mistral, xAI, Together, DeepSeek, Nous) becomes a proxied credential (see [`api/v1alpha1/hermesagent_egress.go`](api/v1alpha1/hermesagent_egress.go)); `config.extraSecrets` adds or overrides one, and each entry must be present in the credentials Secret (under its name or an alias). Two credentials may not share a host. Omit `ca` to have the operator generate a self-signed CA.

> **Note:** This keeps the real keys away from the agent but does not *enforce* egress — `HTTPS_PROXY` is advisory. Keys absent from the credentials Secret reach the agent unchanged.

[↑ Back to Configuration](#configuration)

### `security.rbac`

ServiceAccount and Role configuration. A ServiceAccount is created by default.

```yaml
security:
  rbac:                            # optional; omit to skip RBAC resource creation
    createServiceAccount: true     # optional; defaults to true
    serviceAccountName: my-sa      # optional; used only when createServiceAccount is false
    serviceAccountAnnotations:     # optional; use for cloud provider identity (AWS IRSA, GCP Workload Identity)
      eks.amazonaws.com/role-arn: arn:aws:iam::123456789:role/my-role
    additionalRules:               # optional; extra rules appended to the generated Role
      - apiGroups: [""]
        resources: ["secrets"]
        verbs: ["get", "list"]
```

[↑ Back to Configuration](#configuration)

### `security.networkPolicy`

NetworkPolicy configuration. Created only when this block is present.

Ingress is allowed on the API server port (`hermes.config.apiServer.port`), the webhook port (`hermes.config.webhook.port`), and any additional container ports declared in `hermes.ports`. When a NetworkPolicy is enabled, declare every container port you want reachable in `hermes.ports` — otherwise the default-deny policy will block traffic to it, even if a Service routes to it.

With `allowHTTPS: false`, the init-time fetches (plugins, skills, and distributions) and the egress proxy sidecar's upstream traffic are blocked, so allow them with `additionalEgress`. DNS stays open to any destination unless `allowDNS: false`.

```yaml
security:
  networkPolicy:                   # optional; omit the entire block to skip NetworkPolicy creation
    enabled: true                  # optional; defaults to true when the block is present
    allowedIngressCIDRs:           # optional; CIDRs allowed to reach this agent
      - 10.0.0.0/8
    allowedIngressNamespaces:      # optional; namespaces allowed to reach this agent
      - my-namespace
    allowedEgressCIDRs:            # optional; CIDRs this agent can reach on port 443 (default: any destination); requires allowHTTPS: true
      - 0.0.0.0/0
    allowDNS: true                 # optional; defaults to true (allows port 53)
    allowHTTPS: true               # optional; defaults to true (allows TCP 443 to allowedEgressCIDRs, or anywhere when empty); false drops the rule and rejects allowedEgressCIDRs
    additionalEgress:              # optional; custom egress rules beyond DNS + HTTPS defaults
      - ports:
          - port: 5432
            protocol: TCP
```

[↑ Back to Configuration](#configuration)

### `networking.service`

Service configuration for the agent. Ports defined by `hermes.config.apiServer` and `hermes.config.webhook` are automatically exposed — use `ports` only for additional ports beyond those.

```yaml
networking:
  service:
    type: ClusterIP                # optional; ClusterIP (default) | LoadBalancer | NodePort
    annotations:                   # optional; custom annotations on the Service
      service.beta.kubernetes.io/aws-load-balancer-type: nlb
    ports:                         # optional; additional ports.
      - name: metrics              
        port: 9090
        targetPort: 9090           # optional; defaults to port
        protocol: TCP              # optional; TCP (default) | UDP | SCTP
```

[↑ Back to Configuration](#configuration)

### `networking.ingress`

Optional Ingress for exposing the agent externally.

```yaml
networking:
  ingress:
    enabled: true                  # optional; defaults to false
    className: nginx               # optional; name of the IngressClass to use
    annotations:                   # optional; custom annotations on the Ingress
      cert-manager.io/cluster-issuer: letsencrypt
    hosts:                         # optional; omit if Ingress is not needed
      - host: agent.example.com
        paths:                     # required; at least one path per host
          - path: /                # optional; defaults to /
            pathType: Prefix       # optional; Prefix (default) | Exact | ImplementationSpecific
            port: 8642             # required; backend Service port, e.g. the API server port
    tls:                           # optional; omit if TLS termination is not needed
      - hosts:
          - agent.example.com
        secretName: agent-tls
```

[↑ Back to Configuration](#configuration)

### `extraInitVolumeMounts`

Mount extra volumes into the init containers that install plugins, packages, and skills. `extraVolumeMounts` reaches only the agent container. `extraInitVolumeMounts` reaches `init-hermes`, every `init-profile-<name>`, and the containers of [`hermes.initScripts`](#hermesinitscripts). It does not reach `init-chown-data`, `init-egress`, the searxng init container, or `spec.initContainers`, which carry their own `volumeMounts`.

An inline file already works for a small, fixed value. [`hermes.workspace.files`](#hermesworkspace) copies files into `/opt/data` in `init-hermes`, before the plugins step, so an inline CA certificate there plus a `hermes.env` path under `/opt/data` reaches the plugin install. This field is for what that cannot do. It mounts an existing ConfigMap or Secret, such as a cert-manager or trust-manager bundle, and the mounted file follows the source when it rotates, without a CR edit. The file is not copied to the data volume.

The example installs `hermes.plugins` through a proxy that re-signs TLS with a private CA. The proxy and trust variables are the ones the [`egress`](#egress) proxy sets for the agent.

```yaml
extraVolumes:
  - name: proxy-ca
    configMap:
      name: proxy-ca               # holds the CA certificate under the key ca.crt
extraInitVolumeMounts:             # optional; at most 10
  - name: proxy-ca
    mountPath: /proxy-ca
    readOnly: true
extraVolumeMounts:                 # the agent container needs the same file
  - name: proxy-ca
    mountPath: /proxy-ca
    readOnly: true
hermes:
  env:
    - name: HTTPS_PROXY
      value: http://proxy.example.com:3128
    - name: https_proxy
      value: http://proxy.example.com:3128
    - name: HTTP_PROXY
      value: http://proxy.example.com:3128
    - name: http_proxy
      value: http://proxy.example.com:3128
    - name: NO_PROXY               # keep in-cluster traffic and the Kubernetes API off the proxy
      value: localhost,127.0.0.1,.svc,.cluster.local,$(KUBERNETES_SERVICE_HOST)
    - name: no_proxy
      value: localhost,127.0.0.1,.svc,.cluster.local,$(KUBERNETES_SERVICE_HOST)
    - name: GIT_SSL_CAINFO         # git, which clones plugins and skills
      value: /proxy-ca/ca.crt
    - name: REQUESTS_CA_BUNDLE     # Python requests, used by hermes itself
      value: /proxy-ca/ca.crt
    - name: SSL_CERT_FILE          # OpenSSL clients such as curl, and Python ssl
      value: /proxy-ca/ca.crt
    - name: NODE_EXTRA_CA_CERTS    # Node, which runs npm installs
      value: /proxy-ca/ca.crt
  plugins:
    - identifier: owner/repo
```

Only the plugin install was tested through a proxy, with a local mitmproxy. The other variables follow `GetAgentProxyEnv` and cover the git, Python, and Node steps they name.

Every path that `hermes.env` names must also be mounted through `extraVolumeMounts`. `hermes.env` reaches the agent container too. A trust variable that points at a missing file there makes TLS fail for that client. A CA file set in `SSL_CERT_FILE` replaces the system bundle for that client, so the file must hold every CA the agent needs, or the proxy must carry all of its traffic. If `security.networkPolicy` is on, allow the proxy port with `additionalEgress`, because the default rule allows only 443 and DNS.

Mount paths must not be `/opt/data`, `/bootstrap`, `/tmp`, or start with `/hermes-`. The API rejects those, including the trailing-slash forms such as `/tmp/`, and rejects two entries with the same `mountPath`. Together these are every path the operator mounts into `init-hermes`, `init-profile-<name>`, and the initScripts containers, so no clash with an operator mount is left for the `StatefulSet` to catch, apart from odd spellings such as `//tmp` or `/opt//data`. The admission rule cannot normalize those, because a regex on a mount path exceeds the CEL cost budget. A path nested under a reserved one, such as `/opt/data/ca`, is legal. The [`egress`](#egress) proxy does not cover the init containers, because it starts after them. A change to this field starts a rolling restart of the `StatefulSet`'s pods.

[↑ Back to Configuration](#configuration)

### `suspend`

Pause the agent by scaling its StatefulSet to 0 without deleting the resource or its data.

```yaml
suspend: true                      # optional; defaults to false
```

[↑ Back to Configuration](#configuration)

### `automountServiceAccountToken`

Stop Kubernetes from mounting a ServiceAccount API token into the agent pod. The agent runs model-authored shell commands, and most setups give those commands no reason to reach the Kubernetes API.

```yaml
automountServiceAccountToken: false  # optional; omit to keep the ServiceAccount's setting
```

Omitting the field leaves the decision to the ServiceAccount, which mounts the token by default. The pod-level value wins over the ServiceAccount's, so the field works for the operator-created ServiceAccount and for one named in [`security.rbac`](#securityrbac). The setting is pod-wide, so user `sidecars` and `initContainers` lose the token too. Leave the token mounted if the agent needs the Kubernetes API, for example when `security.rbac.additionalRules` grants it access. To give one container API access, add a projected `serviceAccountToken` volume to `extraVolumes`, then mount it with `extraVolumeMounts` for the main container or with the container's own `volumeMounts` for a sidecar or init container. A change to this value starts a rolling restart of the `StatefulSet`'s pods.

[↑ Back to Configuration](#configuration)

### `hostUsers`

Run the agent pod in its own [user namespace](https://kubernetes.io/docs/concepts/workloads/pods/user-namespaces/). The agent container runs as root, and a user namespace maps that root to an unprivileged UID on the node, so a container breakout does not land on the node as root.

```yaml
hostUsers: false                   # optional; omit to share the host user namespace
```

Omitting the field, or setting it to `true`, leaves the pod in the host user namespace — the Kubernetes default. A change to this value starts a rolling restart of the `StatefulSet`'s pods.

User namespaces are stable as of Kubernetes v1.36, where the `UserNamespacesSupport` feature gate is locked on and ignored; they were on by default for several releases before that. What still gates the feature is the node. The pod must land on a Linux node meeting [the requirements](https://kubernetes.io/docs/concepts/workloads/pods/user-namespaces/#before-you-begin): kernel 6.3 or newer, a CRI runtime that supports user namespaces (containerd 2.0+ or CRI-O 1.25+), and idmap-capable filesystems both for the kubelet directory and for every volume the pod mounts. Where only some nodes in a cluster qualify, schedule the agent onto one that does.

[↑ Back to Configuration](#configuration)

### `podAnnotations`

Add custom annotations to the agent's pod template. Changing any key/value triggers a rolling restart of the StatefulSet's pods — set a key like `rotatedAt` to an RFC3339 timestamp and update it whenever a restart is needed, equivalent to `kubectl rollout restart statefulset`.

```yaml
podAnnotations:                      # optional
  rotatedAt: "2026-07-06T12:00:00Z"  # any change here triggers a rolling restart
```

[↑ Back to Configuration](#configuration)

### `podLabels`

Add labels to the agent's pod template.  An object that selects pods by label, such as a `NetworkPolicy` or a `PodMonitor`, can then select the agent pod.

```yaml
podLabels:                           # optional
  example.com/internet-client: "true"
  example.com/traefik-route: "true"
```

The operator-managed `app.kubernetes.io/name`, `app.kubernetes.io/instance` and `app.kubernetes.io/managed-by` labels are applied last and always win.  An entry in `podLabels` cannot shadow one of them, and cannot break the `StatefulSet` pod selector.  The labels go on the **pod template only**; the `StatefulSet` labels do not change.  A change to any key starts a rolling restart.

[↑ Back to Configuration](#configuration)

### `priorityClassName`

Assign the agent `Pod` a [`PriorityClass`](https://kubernetes.io/docs/concepts/scheduling-eviction/pod-priority-preemption/).  A `PriorityClass` controls the `Pod`'s scheduling order.  It also controls how early the `Pod` is evicted under node pressure.

```yaml
priorityClassName: system-cluster-critical  # optional; omit to use the cluster's globalDefault
```

The `PriorityClass` must already exist in the cluster.  The operator does not create it.  A change to this value starts a rolling restart of the `StatefulSet`'s pods.

[↑ Back to Configuration](#configuration)

### `runtimeClassName`

Run the agent `Pod` under a named [`RuntimeClass`](https://kubernetes.io/docs/concepts/containers/runtime-class/).  This replaces the cluster's default container runtime for this `Pod`.  The agent executes model-authored shell commands, so a sandboxed runtime such as gVisor or Kata Containers is a good fit for it.

```yaml
runtimeClassName: kata-qemu          # optional; omit to use the cluster default runtime
```

The `RuntimeClass` must already exist in the cluster.  The operator does not create it.  A change to this value starts a rolling restart of the `StatefulSet`'s pods.

[↑ Back to Configuration](#configuration)

## Heartbeat

The operator sends an **anonymous heartbeat** via [PostHog](https://posthog.com) so we can count how many operator installations are running. Prometheus telemetry (reconciliation metrics) stays entirely in your cluster; the heartbeat is the only call home, and it can be disabled.

What is collected (and nothing else):

- An **anonymous deployment ID** — a random UUID generated each time a controller starts. It is not persisted and contains no user, cluster, or host information. Every running controller sends its own heartbeat, so the distinct number of deployment IDs in a recent window equals the number of running installations.
- The **operator version**.

What is **not** collected: agent names, namespaces, configuration, workspace contents, hostnames, IP addresses, or any other user-identifiable data.

To disable the heartbeat, set `manager.heartbeat.enabled=false` when installing:

```sh
helm upgrade hermes-agent-operator oci://ghcr.io/hermeum/charts/hermes-agent-operator \
  --install --namespace hermes-agent --create-namespace \
  --set manager.heartbeat.enabled=false
```

or run the manager with `--heartbeat-disabled`.

## FAQ

**Q: How are things self-installed by Hermes managed via the custom resource?**

They aren't. The operator only manages what is explicitly declared in the `HermesAgent` custom resource. Anything Hermes installs on its own at runtime (plugins, packages, etc.) is outside the operator's control and will not be reconciled.

**Q: How do I make binaries, packages, etc. persistent?**

Only the `HERMES_HOME` path (`/opt/data`) is persisted across pod restarts. Anything that needs to survive a restart must be placed under `HERMES_HOME`. The operator sets `HOME=/opt/data/home` so tools that respect `$HOME` will write there automatically.

**Q: The agent is stuck in `Init`. How do I find out why?**

Check `status.conditions` first. When an init container fails, the operator sets an `InitFailed` condition naming the container and the detail Kubernetes reported for it, which is the tail of that container's log when the step wrote no message of its own:

```sh
kubectl get hermesagent my-agent -o jsonpath='{.status.conditions[?(@.type=="InitFailed")]}'
```

`status.reason` carries the same short code (`Error`, `ImagePullBackOff`, `CrashLoopBackOff`) in preference to the `PodInitializing` a `Pod` reports while its init containers are still being worked through. For the full log of the failing step, use the container name from the condition:

```sh
kubectl logs my-agent-0 -c init-hermes
```

The condition clears on its own once no init container reports a failure.

**Q: Why does the Hermes container run as root?**

The official Hermes image uses [s6-overlay](https://github.com/just-containers/s6-overlay), which requires the process to start as root for service supervision setup. Once initialisation is complete, s6-overlay drops privileges and runs the agent as the `hermes` user (`10000:10000`).

## Community

Join our [Discord](https://discord.gg/zZSUqa2egD) to ask questions and share feedback.

## Contributing

See [CONTRIBUTING.md](./CONTRIBUTING.md).

## License

Copyright 2026. Licensed under the [MIT License](./LICENSE).
