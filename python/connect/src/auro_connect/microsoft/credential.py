"""How Connect signs in to Microsoft Graph and the Management Activity API.

A certificate, from a file on a laptop or from a secret variable on a host with
no file store for it (DAE, ADR-006), or workload identity on AKS,
where the cluster gives the pod a federated token file through
`AZURE_FEDERATED_TOKEN_FILE`. All are app-only, as Connect's app registration
is (deploy/entra/README.md). The async credentials suit msgraph-sdk's client.
"""

from azure.core.credentials_async import AsyncTokenCredential
from azure.identity.aio import CertificateCredential, WorkloadIdentityCredential

from auro_connect.config import Config, ConfigError


def credential(config: Config) -> AsyncTokenCredential:
    """The credential config.credential names, for config's tenant and app."""
    c = config.credential
    if c.kind == "certificate":
        if c.pem is not None:
            try:
                return CertificateCredential(
                    config.tenant_id, config.client_id, certificate_data=c.pem
                )
            except ValueError:
                # Such as a variable saved on one line, its newlines as "\n". The
                # parser's own error wouldn't name the setting.
                raise ConfigError(
                    "credential.pem isn't a certificate and key Connect can read"
                ) from None
        if c.path is None:  # config.load refuses this; the check keeps the types honest
            raise ValueError("a certificate credential needs a path or pem")
        return CertificateCredential(
            config.tenant_id, config.client_id, certificate_path=str(c.path)
        )
    return WorkloadIdentityCredential(tenant_id=config.tenant_id, client_id=config.client_id)
