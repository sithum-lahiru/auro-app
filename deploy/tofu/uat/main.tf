locals {
  location         = "canadacentral"
  admin_username   = "auro"
  coolify_username = "coolify"
  # Models stay in Canada East (ADR-020).
  model_location = "canadaeast"
}

resource "azurerm_resource_group" "uat" {
  name     = "${var.name_prefix}-rg"
  location = local.location
}

resource "azurerm_virtual_network" "uat" {
  name                = "${var.name_prefix}-vnet"
  location            = azurerm_resource_group.uat.location
  resource_group_name = azurerm_resource_group.uat.name
  address_space       = ["10.62.0.0/16"]
}

resource "azurerm_subnet" "vm" {
  name                 = "vm"
  resource_group_name  = azurerm_resource_group.uat.name
  virtual_network_name = azurerm_virtual_network.uat.name
  address_prefixes     = ["10.62.1.0/24"]
}

# Inbound is 80 and 443 from anywhere and 22 from ssh_sources, and nothing else:
# the last rule refuses what Azure's default rules would let in from the network.
resource "azurerm_network_security_group" "vm" {
  name                = "${var.name_prefix}-nsg"
  location            = azurerm_resource_group.uat.location
  resource_group_name = azurerm_resource_group.uat.name
}

# Coolify's proxy serves the console, the hook and the Teams bot to the internet.
#trivy:ignore:AZU-0047
resource "azurerm_network_security_rule" "web" {
  name                        = "web"
  priority                    = 100
  direction                   = "Inbound"
  access                      = "Allow"
  protocol                    = "Tcp"
  source_port_range           = "*"
  destination_port_ranges     = ["80", "443"]
  source_address_prefix       = "*"
  destination_address_prefix  = "*"
  resource_group_name         = azurerm_resource_group.uat.name
  network_security_group_name = azurerm_network_security_group.vm.name
}

resource "azurerm_network_security_rule" "ssh" {
  name                        = "ssh"
  priority                    = 110
  direction                   = "Inbound"
  access                      = "Allow"
  protocol                    = "Tcp"
  source_port_range           = "*"
  destination_port_range      = "22"
  source_address_prefixes     = var.ssh_sources
  destination_address_prefix  = "*"
  resource_group_name         = azurerm_resource_group.uat.name
  network_security_group_name = azurerm_network_security_group.vm.name
}

resource "azurerm_network_security_rule" "deny_rest" {
  name                        = "deny-rest"
  priority                    = 4096
  direction                   = "Inbound"
  access                      = "Deny"
  protocol                    = "*"
  source_port_range           = "*"
  destination_port_range      = "*"
  source_address_prefix       = "*"
  destination_address_prefix  = "*"
  resource_group_name         = azurerm_resource_group.uat.name
  network_security_group_name = azurerm_network_security_group.vm.name
}

resource "azurerm_public_ip" "vm" {
  name                = "${var.name_prefix}-ip"
  location            = azurerm_resource_group.uat.location
  resource_group_name = azurerm_resource_group.uat.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

# The VM is UAT's public endpoint, behind the security group above.
#trivy:ignore:AZU-0076
resource "azurerm_network_interface" "vm" {
  name                = "${var.name_prefix}-nic"
  location            = azurerm_resource_group.uat.location
  resource_group_name = azurerm_resource_group.uat.name

  ip_configuration {
    name                          = "primary"
    subnet_id                     = azurerm_subnet.vm.id
    private_ip_address_allocation = "Dynamic"
    public_ip_address_id          = azurerm_public_ip.vm.id
  }
}

resource "azurerm_network_interface_security_group_association" "vm" {
  network_interface_id      = azurerm_network_interface.vm.id
  network_security_group_id = azurerm_network_security_group.vm.id
}

# The registry's client assertion for the console app. It has no Azure role.
resource "azurerm_user_assigned_identity" "console" {
  name                = "${var.name_prefix}-console"
  location            = azurerm_resource_group.uat.location
  resource_group_name = azurerm_resource_group.uat.name
}

# The gateway's token for the OpenAI account, its only role.
resource "azurerm_user_assigned_identity" "gateway" {
  name                = "${var.name_prefix}-gateway"
  location            = azurerm_resource_group.uat.location
  resource_group_name = azurerm_resource_group.uat.name
}

resource "azurerm_linux_virtual_machine" "uat" {
  name                            = "${var.name_prefix}-vm"
  location                        = azurerm_resource_group.uat.location
  resource_group_name             = azurerm_resource_group.uat.name
  size                            = var.vm_size
  admin_username                  = local.admin_username
  disable_password_authentication = true
  network_interface_ids           = [azurerm_network_interface.vm.id]
  # The dry run's trial could use only v7 sizes of this shape in Canada Central,
  # which take NVMe disks only. The Ubuntu image supports both controllers.
  disk_controller_type = "NVMe"

  dynamic "admin_ssh_key" {
    for_each = var.ssh_public_keys
    content {
      username   = local.admin_username
      public_key = admin_ssh_key.value
    }
  }

  # Coolify signs in as its own user, set up as Coolify's non-root guide asks:
  # only its key, sudo with no password, an account that isn't locked but has no
  # password that can match (NP isn't a hash), and /data/coolify its own before
  # the server is added. cloud-init reads this once, at first boot, so a new
  # Coolify key means a new VM. yamlencode, not a heredoc, because a heredoc keeps
  # a Windows checkout's CRLF, and a change here replaces the VM.
  custom_data = base64encode("#cloud-config\n${yamlencode({
    users = [
      "default",
      {
        name                = local.coolify_username
        shell               = "/bin/bash"
        sudo                = "ALL=(ALL) NOPASSWD:ALL"
        lock_passwd         = false
        hashed_passwd       = "NP"
        ssh_authorized_keys = [var.coolify_ssh_public_key]
      },
    ]
    runcmd = [
      ["mkdir", "-p", "/data/coolify"],
      ["chown", "-R", "${local.coolify_username}:${local.coolify_username}", "/data/coolify"],
      ["chmod", "-R", "o-rwx", "/data/coolify"],
    ]
  })}")

  identity {
    type = "UserAssigned"
    identity_ids = [
      azurerm_user_assigned_identity.console.id,
      azurerm_user_assigned_identity.gateway.id,
    ]
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }

  # Managed boot diagnostics, so the serial console still reaches the VM if SSH
  # breaks. Neither auro nor coolify has a password, so signing in there first
  # takes az vm user update -g auro-uat-rg -n auro-uat-vm -u auro --password ...
  # That also turns on SSH password sign-in and leaves it on. Afterwards, set
  # PasswordAuthentication back to no in /etc/ssh/sshd_config and
  # /etc/ssh/sshd_config.d/50-cloud-init.conf, restart ssh, and run
  # sudo passwd -l auro.
  boot_diagnostics {}
}

# Keyless: with local auth off the account takes only Entra tokens, and the
# provider doesn't read its keys into state.
resource "azurerm_cognitive_account" "openai" {
  name                  = "${var.name_prefix}-openai"
  location              = local.model_location
  resource_group_name   = azurerm_resource_group.uat.name
  kind                  = "OpenAI"
  sku_name              = "S0"
  custom_subdomain_name = "${var.name_prefix}-openai"
  local_auth_enabled    = false
}

# Each deployment is named after its model. NoAutoUpgrade keeps the version the
# spec names, where the default would move it to Azure's next default.
resource "azurerm_cognitive_deployment" "gpt_41_mini" {
  name                   = "gpt-4.1-mini"
  cognitive_account_id   = azurerm_cognitive_account.openai.id
  version_upgrade_option = "NoAutoUpgrade"

  model {
    format  = "OpenAI"
    name    = "gpt-4.1-mini"
    version = "2025-04-14"
  }

  sku {
    name     = "Standard"
    capacity = var.model_capacity
  }
}

resource "azurerm_cognitive_deployment" "gpt_4o" {
  name                   = "gpt-4o"
  cognitive_account_id   = azurerm_cognitive_account.openai.id
  version_upgrade_option = "NoAutoUpgrade"

  model {
    format  = "OpenAI"
    name    = "gpt-4o"
    version = "2024-11-20"
  }

  sku {
    name     = "Standard"
    capacity = var.model_capacity
  }

  # Azure refuses a second deployment on an account while the first is still
  # being made.
  depends_on = [azurerm_cognitive_deployment.gpt_41_mini]
}

resource "azurerm_role_assignment" "gateway_openai" {
  scope                = azurerm_cognitive_account.openai.id
  role_definition_name = "Cognitive Services OpenAI User"
  principal_id         = azurerm_user_assigned_identity.gateway.principal_id
  principal_type       = "ServicePrincipal"
}
