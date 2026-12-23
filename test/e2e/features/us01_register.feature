@US-01 @auth
Feature: Register an account

  As a visitor
  I want to register with an email, username and password
  So that I can use the app

  @AC-01.1
  Scenario: Register with valid details
    When "alice" registers with email "alice@example.com", username "alice" and password "alice-Passw0rd!"
    Then the request succeeds
    And the response does not contain a password or password hash

  @AC-01.2
  Scenario Outline: Email and username are unique regardless of case
    Given "alice" is a registered user
    When "eve" registers with email "<email>", username "<username>" and password "eve-Passw0rd!"
    Then the request fails with status 409 and error code "conflict"

    Examples:
      | email             | username |
      | ALICE@example.com | eve      |
      | eve@example.com   | Alice    |

  @AC-01.3
  Scenario Outline: Reject invalid registration details
    When "eve" registers with email "<email>", username "<username>" and password "<password>"
    Then the request fails with status 400 and error code "validation_failed"
    And the error details name the field "<field>"

    Examples:
      | email           | username | password      | field    |
      | not-an-email    | eve      | eve-Passw0rd! | email    |
      | eve@example.com |          | eve-Passw0rd! | username |
      | eve@example.com | eve      |               | password |
