@US-02 @auth
Feature: Log in

  As a registered user
  I want to log in
  So that I get an access token and a refresh token

  Background:
    Given "alice" is a registered user

  @AC-02.1
  Scenario Outline: Log in with email or username
    When "alice" logs in with identifier "<identifier>" and password "alice-Passw0rd!"
    Then the request succeeds
    And the response contains an access token and a refresh token

    Examples:
      | identifier        |
      | alice@example.com |
      | alice             |

  @AC-02.2
  Scenario Outline: Reject wrong credentials without saying which part was wrong
    When a visitor logs in with identifier "<identifier>" and password "<password>"
    Then the request fails with status 401 and error code "unauthenticated"

    Examples:
      | identifier | password        |
      | alice      | wrong-password  |
      | nobody     | alice-Passw0rd! |

  @AC-02.3
  Scenario: The access token is signed with a published key
    Given "alice" is logged in
    When a visitor requests the public signing keys
    Then the request succeeds
    And the access token of "alice" verifies against the public signing keys

  @AC-02.4 @time-control @service-level
  Scenario: An access token expires after 15 minutes
    Given "alice" is logged in
    And 16 minutes have passed
    When "alice" requests their profile
    Then the request fails with status 401 and error code "unauthenticated"

  @AC-02.5
  Scenario: A protected endpoint needs an access token
    When a visitor requests the project list
    Then the request fails with status 401 and error code "unauthenticated"
