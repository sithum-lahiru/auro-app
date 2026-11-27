terraform {
  # The same version as .mise.toml, so a different local tofu fails at once.
  required_version = "1.13.2"

  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "5.11.0"
    }
  }

  # Made once by hand (../README.md). Shared key access is off, so state is
  # read with Entra.
  backend "azurerm" {
    storage_account_name = "aurodemouattfstate"
    container_name       = "tfstate"
    key                  = "uat.tfstate"
    use_azuread_auth     = true
  }
}

# The subscription comes from ARM_SUBSCRIPTION_ID, never a file.
provider "azurerm" {
  features {}
}
