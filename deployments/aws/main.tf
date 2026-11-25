# Copyright 2026 Invariant Solutions LLC
# SPDX-License-Identifier: Apache-2.0

terraform {
  required_version = ">= 1.5.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.74.0"
    }
    awscc = {
      source  = "hashicorp/awscc"
      version = "~> 1.111.0"
    }
  }
}

provider "aws" {
  region = var.aws_region
}

provider "awscc" {
  region = var.aws_region
}

locals {
  orders_scopes = [
    "${aws_cognito_resource_server.orders.identifier}/read",
    "${aws_cognito_resource_server.orders.identifier}/write",
  ]
  actor_scope = "${aws_cognito_resource_server.orders.identifier}/act"
}

resource "aws_cognito_user_pool" "platform" {
  name           = "microservice-reference-platform"
  user_pool_tier = "ESSENTIALS"

  admin_create_user_config {
    allow_admin_create_user_only = true
  }

  username_attributes      = ["email"]
  auto_verified_attributes = ["email"]
}

resource "aws_cognito_resource_server" "orders" {
  identifier   = "orders"
  name         = "Orders API"
  user_pool_id = aws_cognito_user_pool.platform.id

  scope {
    scope_name        = "read"
    scope_description = "Read orders"
  }
  scope {
    scope_name        = "write"
    scope_description = "Create orders"
  }
  scope {
    scope_name        = "act"
    scope_description = "Identify the Edge service as a delegation actor"
  }
}

resource "aws_cognito_user_pool_client" "user" {
  name                                 = "edge-user"
  user_pool_id                         = aws_cognito_user_pool.platform.id
  generate_secret                      = false
  explicit_auth_flows                  = ["ALLOW_USER_SRP_AUTH", "ALLOW_REFRESH_TOKEN_AUTH"]
  allowed_oauth_flows_user_pool_client = true
  allowed_oauth_flows                  = ["code"]
  allowed_oauth_scopes                 = concat(["openid"], local.orders_scopes)
  callback_urls                        = [var.callback_url]
  supported_identity_providers         = ["COGNITO"]
  prevent_user_existence_errors        = "ENABLED"
}

resource "awscc_cognito_user_pool_client" "exchange" {
  client_name                           = "edge-delegation"
  user_pool_id                          = aws_cognito_user_pool.platform.id
  generate_secret                       = true
  explicit_auth_flows                   = ["ALLOW_TOKEN_EXCHANGE_DELEGATION"]
  allowed_o_auth_flows_user_pool_client = true
  allowed_o_auth_flows                  = ["client_credentials"]
  allowed_o_auth_scopes                 = local.orders_scopes
  prevent_user_existence_errors         = "ENABLED"
}

resource "awscc_cognito_user_pool_client" "actor" {
  client_name                           = "edge-actor"
  user_pool_id                          = aws_cognito_user_pool.platform.id
  generate_secret                       = true
  explicit_auth_flows                   = ["ALLOW_CLIENT_TOKEN_AUTH"]
  allowed_o_auth_flows_user_pool_client = true
  allowed_o_auth_flows                  = ["client_credentials"]
  allowed_o_auth_scopes                 = [local.actor_scope]
  prevent_user_existence_errors         = "ENABLED"
}

resource "aws_cognito_user_pool_domain" "platform" {
  domain                = "msrp-${lower(replace(aws_cognito_user_pool.platform.id, "_", "-"))}"
  user_pool_id          = aws_cognito_user_pool.platform.id
  managed_login_version = 2
}

resource "aws_cognito_managed_login_branding" "user" {
  client_id                   = aws_cognito_user_pool_client.user.id
  user_pool_id                = aws_cognito_user_pool.platform.id
  use_cognito_provided_values = true
}
