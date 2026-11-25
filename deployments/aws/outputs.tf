# Copyright 2026 Invariant Solutions LLC
# SPDX-License-Identifier: Apache-2.0

output "user_pool_id" {
  value = aws_cognito_user_pool.platform.id
}

output "login_domain" {
  value = "https://${aws_cognito_user_pool_domain.platform.domain}.auth.${var.aws_region}.amazoncognito.com"
}

output "edge_settings" {
  sensitive = true
  value = {
    OIDC_ISSUER              = "https://cognito-idp.${var.aws_region}.amazonaws.com/${aws_cognito_user_pool.platform.id}"
    OIDC_CLIENT_ID           = aws_cognito_user_pool_client.user.id
    OIDC_EXCHANGE_CLIENT_ID  = awscc_cognito_user_pool_client.exchange.client_id
    OIDC_CLIENT_SECRET       = awscc_cognito_user_pool_client.exchange.client_secret
    OIDC_ACTOR_CLIENT_ID     = awscc_cognito_user_pool_client.actor.client_id
    OIDC_ACTOR_CLIENT_SECRET = awscc_cognito_user_pool_client.actor.client_secret
    OIDC_SCOPES              = join(" ", local.orders_scopes)
    OIDC_AUDIENCE            = aws_cognito_resource_server.orders.identifier
    AWS_REGION               = var.aws_region
  }
}
