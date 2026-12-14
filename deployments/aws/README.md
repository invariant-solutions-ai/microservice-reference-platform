# Cognito for Edge delegation

This configuration creates an Essentials user pool, an Orders resource server,
and separate user, delegation, and machine-to-machine actor clients. Token
exchange must be enabled for the AWS account. Cognito charges may apply.

The user client uses the authorization-code flow with PKCE. An administrator
must create and confirm a user; self-registration is disabled. Edge requests
both `orders/read` and `orders/write`, but Orders only permits operations whose
scope is granted to the subject. The default callback is
`http://localhost:3000/callback`; override `callback_url` when needed.

Both confidential clients also permit the OAuth client-credentials grant,
which Cognito requires here to configure their allowed scopes. Protect their
secrets: the delegation client can obtain machine tokens with Orders scopes.

From this directory, run `terraform init` and `terraform apply`. After applying,
run `pwsh -NoProfile -File .\sync-env.ps1` to update the repository-root `.env`
without printing the client secrets. Then set `EDGE_TOKEN_MODE` and
`ORDERS_TOKEN_MODE` to `cognito` and leave `EDGE_LOCAL_CLIENT_AUTH` empty; the
script does not change them. The login URL and pool ID are available
through Terraform outputs.

## Verify token exchange

1. In the AWS console, select the configured region and open the user pool
   identified by `terraform output -raw user_pool_id`. Under **Users**, create
   a user with an email address you control. Sign in with the temporary
   password and complete the password-change prompt.
2. Obtain a user access token through managed login using an
   [authorization-code grant with PKCE](https://docs.aws.amazon.com/cognito/latest/developerguide/using-pkce-in-authorization-code.html).
   Use `terraform output -raw login_domain`, the `.env` value `OIDC_CLIENT_ID`,
   the configured callback URL, and request
   `openid orders/read orders/write`. The callback must exactly match the
   configured URL; use a local client that handles the redirect and exchanges
   the code. Check that the access token contains both Orders scopes;
   an access token from SDK user authentication does not normally contain
   these custom scopes.
3. Use an AWS SDK supporting
   [GetClientToken](https://docs.aws.amazon.com/cognito-user-identity-pools/latest/APIReference/API_GetClientToken.html)
   with `OIDC_ACTOR_CLIENT_ID` as `ClientId` and
   `OIDC_ACTOR_CLIENT_SECRET` as `Secret`. The resulting access token is the
   actor token; it should include `orders/act`.
4. Call
   [GetDerivedToken](https://docs.aws.amazon.com/cognito-user-identity-pools/latest/APIReference/API_GetDerivedToken.html)
   with the user access token as `SubjectToken`, the actor token as
   `ActorToken`, and `ACCESS_TOKEN` for both token types and
   `RequestedTokenType`. Use `OIDC_EXCHANGE_CLIENT_ID` and
   `OIDC_CLIENT_SECRET` for `ClientId` and `ClientSecret`, respectively,
   `orders` for `Audiences`, and `orders/read` and `orders/write` for `Scopes`.
   A successful response should contain a bearer access token with both
   scopes, audience `orders`, and an `act` claim identifying the actor.

Do not print, commit, or share client secrets, authorization codes, or tokens.
Decoding a JWT to inspect claims does not verify its signature.

## Account-level availability

[AWS documentation](https://docs.aws.amazon.com/cognito/latest/developerguide/cognito-user-pools-token-exchange.html)
requires token exchange to be enabled for the account but does not describe
an activation procedure or a Terraform resource for it. Creating the app
client alone does not confirm the operation is available.

If a valid exchange returns `OperationNotEnabledException`, verify the region,
Essentials or Plus pool tier, and delegation app-client flow. Then contact
AWS Support to ask whether token exchange is available or can be enabled for
the account and region. Include the pool ID, region, operation name, error
code, and AWS request ID; do not include tokens or client secrets. A technical
support case requires an eligible AWS Support plan. Follow AWS's
[support case instructions](https://docs.aws.amazon.com/awssupport/latest/user/create-support-case-from-interaction.html).
The error can also indicate a regional or user-pool configuration limitation;
do not assume account enablement is the only possible cause.

Terraform's local state contains client secrets in plaintext. Keep state files
private and never commit or share them. Use a protected, encrypted remote state
backend for shared or production environments. The Orders service verifies
delegated access-token signatures, issuer, `orders` audience, access-token use,
and the delegation app-client ID. Keep it off untrusted networks.
