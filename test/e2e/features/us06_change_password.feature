@US-06 @auth
Feature: Change my password

  As a logged-in user
  I want to change my password
  So that I can keep my account safe

  Background:
    Given "alice" is logged in

  @AC-06.1
  Scenario: The new password replaces the old one
    When "alice" changes their password from "alice-Passw0rd!" to "alice-N3w-Passw0rd!"
    Then the request succeeds
    When a visitor logs in with identifier "alice" and password "alice-Passw0rd!"
    Then the request fails with status 401 and error code "unauthenticated"
    When "alice" logs in with identifier "alice" and password "alice-N3w-Passw0rd!"
    Then the request succeeds

  @AC-06.2
  Scenario: A wrong current password changes nothing
    When "alice" changes their password from "wrong-password" to "alice-N3w-Passw0rd!"
    Then the request fails with status 400 and error code "validation_failed"
    And the error details name the field "current_password"
    When "alice" logs in with identifier "alice" and password "alice-Passw0rd!"
    Then the request succeeds

  @AC-06.3
  Scenario: A password change ends the other sessions only
    Given "alice" has a second session
    When "alice" changes their password from "alice-Passw0rd!" to "alice-N3w-Passw0rd!"
    Then the request succeeds
    When "alice" refreshes the second session
    Then the request fails with status 401 and error code "unauthenticated"
    When "alice" refreshes the session
    Then the request succeeds
