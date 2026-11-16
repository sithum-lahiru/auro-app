variable "name_prefix" {
  description = "The start of every resource's name."
  type        = string
  default     = "auro-uat"
}

variable "ssh_sources" {
  description = "CIDRs allowed on port 22: the Coolify host and named admins."
  type        = list(string)

  validation {
    condition     = length(var.ssh_sources) > 0 && alltrue([for cidr in var.ssh_sources : can(cidrhost(cidr, 0)) && !endswith(cidr, "/0")])
    error_message = "ssh_sources needs at least one CIDR, each valid and none open to everyone (/0)."
  }
}

variable "ssh_public_keys" {
  description = "The named admins' OpenSSH public keys. They sign in as auro. Changing the list replaces the VM: see deploy/tofu/README.md."
  type        = list(string)

  validation {
    condition     = length(var.ssh_public_keys) > 0
    error_message = "ssh_public_keys needs at least one key."
  }
}

variable "coolify_ssh_public_key" {
  description = "The public half of UAT's Coolify key. Coolify signs in as coolify, with only this key. Changing it replaces the VM."
  type        = string

  validation {
    condition     = startswith(var.coolify_ssh_public_key, "ssh-ed25519 ")
    error_message = "coolify_ssh_public_key is one ssh-ed25519 public key."
  }
}

variable "vm_size" {
  description = "The VM's size. It must take NVMe disks, because main.tf asks for them."
  type        = string
  default     = "Standard_D4as_v7"
}

variable "model_capacity" {
  description = "Thousands of tokens per minute for each model deployment, within the Canada East quota."
  type        = number

  validation {
    condition     = var.model_capacity >= 1 && floor(var.model_capacity) == var.model_capacity
    error_message = "model_capacity is a whole number of thousands of tokens per minute, at least 1."
  }
}
