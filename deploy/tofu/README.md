# OpenTofu

`uat/` holds UAT's Azure side: the resource group, network, VM, both managed identities and the OpenAI account in Canada East (AURO-62). A person applies it from a laptop. CI never applies it; it only formats, validates and scans it, through `make check-deploy`.

## Who runs it

Someone with these roles on the demo subscription:

- Contributor, for the resources.
- Role Based Access Control Administrator, User Access Administrator or Owner, because `main.tf` gives the gateway identity a role on the OpenAI account.
- Storage Blob Data Contributor on the state storage account. State is read with Entra, not a key, and Owner alone doesn't grant that.

## Running it

From Git Bash at the repo root:

```bash
mise install                    # tofu at the version in .mise.toml
az login --tenant <demo tenant>
export ARM_SUBSCRIPTION_ID=<demo subscription>
export MSYS_NO_PATHCONV=1       # or Git Bash rewrites --scope /subscriptions/... as a Windows path
cp deploy/tofu/uat/uat.tfvars.example deploy/tofu/uat/uat.tfvars
tofu -chdir=deploy/tofu/uat init
tofu -chdir=deploy/tofu/uat plan -var-file=uat.tfvars -out=uat.tfplan
tofu -chdir=deploy/tofu/uat apply uat.tfplan
```

`uat.tfvars`, `uat.tfplan` and `.terraform/` stay on your laptop, and state stays in the storage account below. Delete `uat.tfplan` after apply, because it holds a copy of the state in plain text. The tenant and subscription come from your shell, never from a file in the repo.

If your own IP changes, port 22 times out. Put the new one in `ssh_sources`, then plan and apply. The plan should only update `azurerm_network_security_rule.ssh` in place.

A change to `ssh_public_keys` or `coolify_ssh_public_key` is different: it replaces the VM, and Postgres, Docker and Coolify's setup go with the old disk. Azure can't change a VM's SSH keys, and cloud-init runs only at first boot. The plan says `forces replacement`, but `apply uat.tfplan` doesn't ask again. To give another admin access, add their key to `auro` instead, and leave `ssh_public_keys` alone:

```bash
az vm user update -g auro-uat-rg -n auro-uat-vm -u auro --ssh-key-value "<their public key>"
```

## The state storage account

Made once by hand before the first `tofu init`, in its own resource group, so a `tofu destroy` of UAT leaves it alone. A new subscription first needs its resource providers registered, or the storage commands report `SubscriptionNotFound`:

```bash
for ns in Microsoft.Storage Microsoft.Network Microsoft.Compute Microsoft.ManagedIdentity Microsoft.CognitiveServices; do
  az provider register --namespace "$ns" --wait
done
```

```bash
az group create --name auro-uat-tfstate --location canadacentral
az storage account create --name aurodemouattfstate --resource-group auro-uat-tfstate \
  --location canadacentral --sku Standard_LRS --kind StorageV2 \
  --allow-shared-key-access false --allow-blob-public-access false \
  --min-tls-version TLS1_2 --https-only true
az role assignment create --role "Storage Blob Data Contributor" \
  --assignee-object-id "$(az ad signed-in-user show --query id -o tsv)" --assignee-principal-type User \
  --scope "$(az storage account show --name aurodemouattfstate --resource-group auro-uat-tfstate --query id -o tsv)"
az storage container create --name tfstate --account-name aurodemouattfstate --auth-mode login
```

The role can take a few minutes to apply. If the container command says you aren't authorised, wait and run it again. The backend in `uat/versions.tf` names this account and container, with `use_azuread_auth = true`. Storage account names are global, so if `aurodemouattfstate` is taken, change it there and here.
