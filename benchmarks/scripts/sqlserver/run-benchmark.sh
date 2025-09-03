#!/bin/bash

/opt/mssql-tools/bin/sqlcmd -S localhost -U sa -P "YourStrong!Passw0rd" -d Chinook -i /chinook/queries.sql
