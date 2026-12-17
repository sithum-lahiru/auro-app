# Tasks: AURO-126 Connect's config file on DAE and UAT

About 150 changed lines, so direct commits on `AURO-126/kasun/ConnectConfig`, then one final PR into `develop` before Friday 18 Dec's 0.8.0 cut. Tasks 2.1 to 2.3 come before the final PR. DAE's certificate is made, and Thahsan sets it and the other values for task 2.4 during the trial. The ticket is done once Connect reads the tenant on UAT (task 3.3), after the merge.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR, and answers "I'm not sure about". Check: his approval is on the PR. Done 16 Dec: #620, round 2
- [x] 0.2 `docker compose version` on DAE's and UAT's servers. Check: both are 2.23.1 or later, written in `deviations.md`. Done 16 Dec: UAT v5.8.0, DAE v5.1.4

## 1. The mount

- [x] 1.1 Both Coolify files: `configs.connect_config`, and `connect`'s mount and comment, which no longer says the mount is missing. Check: `scripts/check-coolify-files.sh` passes
- [x] 1.2 `coolify.env.example`: `CONNECT_CONFIG_TOML`, and `CONNECT_CONFIG`'s comment names `/etc/auro/connect.toml`. Check: `docker compose config -q` exits 0 on both files with their env examples
- [x] 1.3 `scripts/check-connect-config.sh`, and its line in `make/deploy.mk`. Check: "Connect unconfigured" and "the text as written" pass, and the script fails on a temp copy with `:?` in place of `:-`
- [x] 1.4 `docs/DEPLOYMENT.md`, "Connect on DAE": step 3 becomes the steps. They add `CONNECT_CONFIG_TOML` by hand on Environment Variables, as Literal and multiline (decision 6), run the placeholder check first, use the escape only if the name is filled in (decision 3), and check the file only with `grep -c` (decision 7). The section says UAT takes the same steps. Check: no "still open" is left

## 2. The trial on DAE, with Thahsan

- [x] 2.0 Agree a time for the trial with Thahsan, and tell whoever is checking on DAE then, because each deploy restarts its services. Check: the time is agreed. Done 16 Dec: that evening
- [x] 2.1 Thahsan points DAE's Compose resource at `AURO-126/kasun/ConnectConfig`. Check: "Show Deployable Compose" has `configs.connect_config` and `connect`'s mount. Done 16 Dec: Coolify v4.7.11 kept both
- [x] 2.2 Deploy, with no `CONNECT_CONFIG_TOML` in Coolify. Check: "DAE comes up unconfigured". Done 16 Dec
- [x] 2.3 Set DAE's config text and the placeholder certificate, then redeploy. Try the text as written first, and only if the name is filled in, the escape from decision 3. Check: "the certificate's name reaches Connect", and `deviations.md` says which form worked. Done 16 Dec: with the canary in place of the placeholder, as written, no escape
- [x] 2.4 Thahsan sets DAE's own certificate and the other values, and `CONNECT_CONFIG`, then redeploys. Check: "DAE reads the tenant": `interaction_export`'s `connect.run` line has `outcome` `ok`, and `deviations.md` has the `labels` and `audit` outcomes. Done 16 Dec: all three `ok`, after a `'` in the text and a restart of `connect`
- [x] 2.5 Thahsan points DAE's Compose resource back at `develop`. Check: Coolify shows `develop`. Done 16 Dec

## 3. Close

- [x] 3.1 `make check` and `make check-deploy` are green, and the locked suites of AURO-7, AURO-8, AURO-29, AURO-62, AURO-67, AURO-114 and AURO-122 pass in WSL, or fail only as they do on the merge base. Check: any failure also fails on the merge base, and is in `deviations.md`, such as AURO-67's "Coolify's compose file fails loudly" (`migrate`'s command, failing on `develop` at 0fe9aaf7). Done 17 Dec: in `deviations.md`
- [ ] 3.2 `/self-review`, then the final PR into `develop` before Friday 18 Dec's cut, which archives this change. Done when Thahsan has squash-merged it
- [ ] 3.3 The first UAT deploy that carries this. Check: "UAT comes up unconfigured". Then, for the 8 Jan demo, Thahsan sets UAT's certificate and values by the same steps, and redeploys. Check: "UAT reads the tenant": `interaction_export`'s `connect.run` line on UAT has `outcome` `ok`
