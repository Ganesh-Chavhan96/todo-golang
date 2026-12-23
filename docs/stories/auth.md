# Account and session stories

Index and step glossary: [README](README.md).

## US-01: Register an account

As a visitor, I want to register with an email, username and password, so that I can use the app.

- AC-01.1: Valid details create an account. No response ever contains the password or its hash
- AC-01.2: Email and username are each unique, ignoring case. A duplicate gets 409 `conflict`
- AC-01.3: A missing or malformed field gets 400 `validation_failed`, and `details` names the field

## US-02: Log in

As a registered user, I want to log in, so that I get an access token and a refresh token.

- AC-02.1: Email or username plus the password returns an access token and a refresh token
- AC-02.2: A wrong password and an unknown identifier both get 401 `unauthenticated`
- AC-02.3: The access token is an EdDSA JWT that verifies against the published JWKS
- AC-02.4: An access token expires after 15 minutes
- AC-02.5: A protected endpoint without an access token gets 401 `unauthenticated`

## US-03: Refresh a session

As a logged-in user, I want my refresh token to rotate on every use, so that a stolen token can't be used quietly.

- AC-03.1: A refresh returns a new access token and a new refresh token
- AC-03.2: Reusing an old refresh token gets 401 and revokes every token in its family
- AC-03.3: Revoking one family leaves the user's other sessions working
- AC-03.4: A refresh token expires after 7 days

## US-04: Log out

As a logged-in user, I want to log out, so that my tokens stop working.

- AC-04.1: After logout, the access token gets 401 from the auth service
- AC-04.2: After logout, the access token gets 401 from the todo service too
- AC-04.3: After logout, no refresh token of that family works

## US-05: View and update my profile

As a logged-in user, I want to view and update my profile, so that other members see the right name.

- AC-05.1: I can view my email and username. The password hash is never returned
- AC-05.2: I can change my display name

## US-06: Change my password

As a logged-in user, I want to change my password, so that I can keep my account safe.

- AC-06.1: With the correct current password, the new password works and the old one doesn't
- AC-06.2: A wrong current password gets 400 `validation_failed` on `current_password`, and the password is unchanged
- AC-06.3: A password change revokes my other refresh token families. The current session keeps working
