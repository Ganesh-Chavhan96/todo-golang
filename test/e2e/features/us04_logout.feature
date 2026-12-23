@US-04 @auth
Feature: Log out

  As a logged-in user
  I want to log out
  So that my tokens stop working

  Background:
    Given "alice" is logged in

  @AC-04.1
  Scenario: Logging out revokes the access token
    When "alice" logs out
    Then the request succeeds
    When "alice" requests their profile
    Then the request fails with status 401 and error code "unauthenticated"

  @AC-04.2
  Scenario: The todo service also rejects a logged-out access token
    Given "alice" has logged out
    When "alice" requests the project list
    Then the request fails with status 401 and error code "unauthenticated"

  @AC-04.3
  Scenario: Logging out revokes the refresh token family
    Given "alice" has logged out
    When "alice" refreshes the session
    Then the request fails with status 401 and error code "unauthenticated"
