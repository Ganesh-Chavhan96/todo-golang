@US-05 @auth
Feature: View and update my profile

  As a logged-in user
  I want to view and update my profile
  So that other members see the right name

  Background:
    Given "alice" is logged in

  @AC-05.1
  Scenario: View my profile
    When "alice" requests their profile
    Then the request succeeds
    And the profile has email "alice@example.com" and username "alice"
    And the response does not contain a password or password hash

  @AC-05.2
  Scenario: Update my display name
    When "alice" changes their display name to "Alice A"
    Then the request succeeds
    When "alice" requests their profile
    Then the profile has display name "Alice A"
