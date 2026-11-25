# Copyright 2026 Invariant Solutions LLC
# SPDX-License-Identifier: Apache-2.0

variable "aws_region" {
  description = "AWS region for the Cognito user pool."
  type        = string
  default     = "us-east-1"
}

variable "callback_url" {
  description = "OAuth authorization-code callback URL for the user client."
  type        = string
  default     = "http://localhost:3000/callback"
}
