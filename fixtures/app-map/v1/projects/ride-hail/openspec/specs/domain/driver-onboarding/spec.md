<!-- stele: spec v1 -->
# driver-onboarding Specification

## Purpose

Documents and checks before a driver can go online.

## Requirements

### Requirement: Require documents
Verification-ID: req.domaindriveronboarding.b5ff3df8cba9

A driver SHALL provide every required document before an application is reviewed.

#### Scenario: Hold an incomplete application
Verification-ID: scn.domaindriveronboarding.a1a3b42d774f

- **WHEN** a driver submits with a missing document
- **THEN** the application is held until the document is added

### Requirement: Verify before going online
Verification-ID: req.domaindriveronboarding.a686d0553e0e

A driver SHALL NOT go online before an operator has approved the application.

#### Scenario: Block an unverified driver
Verification-ID: scn.domaindriveronboarding.4f648db0c2f2

- **WHEN** an unverified driver tries to go online
- **THEN** going online is refused
