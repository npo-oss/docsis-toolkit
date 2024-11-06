# DOCSIS Toolkit

DOCSIS Toolkit is a comprehensive tool designed to interface with DOCSIS cable modems and CMTS, providing functionalities like PNM analysis, spectrum data handling, and more.

## Project Structure
- `cmd/`: Contains the main application entry point.
- `config/`: Handles configuration loading and management.
- `handlers/`: Contains all SNMP and DOCSIS-related handlers.
- `frontend/`: Contains the web-based frontend code.
- `Makefile`: Build and management commands for the project.

## Configuration
Edit `config.yaml` to customize settings such as:
- SNMP community strings
- Nameservers
- TFTP server details
- HTTP port and whether to serve the frontend


## Building and Running
### Build
```bash
make build
