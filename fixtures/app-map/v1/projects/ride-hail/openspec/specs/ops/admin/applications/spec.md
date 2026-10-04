<!-- stele: spec v1 -->
# applications Specification

## Purpose

Let operators review the applications of drivers.

## Requirements

### Requirement: List driver applications
Verification-ID: req.opsadminapplications.a1c93a1db6de

The operations admin SHALL list driver applications with their status.

#### Scenario: Open the queue
Verification-ID: scn.opsadminapplications.203a80128636

- **WHEN** an operator opens the applications
- **THEN** the applications are listed with their status

### Requirement: Decide on an application
Verification-ID: req.opsadminapplications.fd16ad064d57

The operations admin SHALL let an operator approve or reject an application after reading its documents.

#### Scenario: Approve an application
Verification-ID: scn.opsadminapplications.86fa3dded1b0

- **WHEN** an operator approves an application
- **THEN** the driver can go online
