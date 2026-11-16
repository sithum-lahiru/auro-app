output "public_ip" {
  description = "The VM's address, for Coolify's server and the DNS records."
  value       = azurerm_public_ip.vm.ip_address
}

output "console_identity_client_id" {
  description = "AURO_CONSOLE_IDENTITY_CLIENT_ID in Coolify's UAT values."
  value       = azurerm_user_assigned_identity.console.client_id
}

output "console_identity_principal_id" {
  description = "The subject of the console app's federated credential (task 1.7)."
  value       = azurerm_user_assigned_identity.console.principal_id
}

output "gateway_identity_client_id" {
  description = "AZURE_CLIENT_ID for the gateway on UAT, which AURO-122 sets."
  value       = azurerm_user_assigned_identity.gateway.client_id
}

output "openai_endpoint" {
  description = "The OpenAI account's endpoint, which takes only Entra tokens."
  value       = azurerm_cognitive_account.openai.endpoint
}
