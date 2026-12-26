@US-26 @ratelimit
Feature: Limit request rates

  As an operator
  I want login and API calls to be rate limited
  So that abuse can't overload the service or guess passwords

  @AC-26.1
  Scenario: The sixth login for one account within a minute is limited
    Given "alice" is a registered user
    When a visitor sends 6 logins for identifier "alice" within one minute
    Then the first 5 responses are not rate limited
    And the request fails with status 429 and error code "rate_limited"
    And the response has a "Retry-After" header

  @AC-26.2 @service-level
  Scenario: The 21st login from one address within a minute is limited
    When a visitor sends 21 logins for different identifiers within one minute
    Then the first 20 responses are not rate limited
    And the request fails with status 429 and error code "rate_limited"
    And the response has a "Retry-After" header

  @AC-26.3
  Scenario: A burst above the API limit is limited
    Given "alice" is logged in
    When "alice" sends 100 project list requests at once
    Then at least 40 responses succeed
    And at least one response fails with status 429 and error code "rate_limited"
    And every rate-limited response has a "Retry-After" header

  @AC-26.4
  Scenario: Responses show the rate limit
    Given "alice" is logged in
    When "alice" requests the project list
    Then the response has "RateLimit-*" headers
