# Portal configuration files

This folder holds one deployment's `portal-config.json` (not committed), its
example and schema, and the branding files in `assets/`. Compose mounts it
read-only into the frontend container at `/etc/moh-sso/portal`.

```sh
cp infra/portal/portal-config.example.json infra/portal/portal-config.json
make portal-config-check
```

Every setting, how to apply a change and the limits are in
[Portal configuration](../../docs/portal-configuration.md).
