"""Which credential Connect signs in with (AURO-76 group 7)."""

from datetime import timedelta
from pathlib import Path

import pytest
from azure.identity.aio import CertificateCredential, WorkloadIdentityCredential

from auro_connect.config import Config, ConfigError, Credential, Schedules
from auro_connect.microsoft.credential import credential


def test_workload_identity_reads_the_pods_token_file(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    token = tmp_path / "token"
    token.write_text("nw-federated-token")  # fictional
    monkeypatch.setenv("AZURE_FEDERATED_TOKEN_FILE", str(token))
    every = timedelta(minutes=5)
    config = Config(
        vendor="microsoft",
        tenant_id="5eed0000-0000-4000-8000-0000000000a1",
        client_id="5eed0000-0000-4000-8000-0000000000a2",
        credential=Credential(kind="workload_identity"),
        ref_key=bytes(32),
        schedules=Schedules(labels=every, interaction_export=every, audit=every),
        resources=(),
    )
    assert isinstance(credential(config), WorkloadIdentityCredential)


def test_a_certificate_from_a_secret_variable_needs_no_file(a_certificate: str) -> None:
    every = timedelta(minutes=5)
    config = Config(
        vendor="microsoft",
        tenant_id="5eed0000-0000-4000-8000-0000000000a1",
        client_id="5eed0000-0000-4000-8000-0000000000a2",
        credential=Credential(kind="certificate", pem=a_certificate.encode()),
        ref_key=bytes(32),
        schedules=Schedules(labels=every, interaction_export=every, audit=every),
        resources=(),
    )
    assert isinstance(credential(config), CertificateCredential)


def test_a_certificate_saved_on_one_line_is_refused_by_its_setting(a_certificate: str) -> None:
    every = timedelta(minutes=5)
    config = Config(
        vendor="microsoft",
        tenant_id="5eed0000-0000-4000-8000-0000000000a1",
        client_id="5eed0000-0000-4000-8000-0000000000a2",
        credential=Credential(kind="certificate", pem=a_certificate.replace("\n", "\\n").encode()),
        ref_key=bytes(32),
        schedules=Schedules(labels=every, interaction_export=every, audit=every),
        resources=(),
    )
    with pytest.raises(ConfigError, match=r"credential\.pem") as err:
        credential(config)
    assert "MII" not in str(err.value) and err.value.__cause__ is None
