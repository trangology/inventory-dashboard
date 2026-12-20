-- Runs once, when the Compose database volume is first created.
-- The end-to-end tests use this separate database and empty it on every test.
CREATE DATABASE inventory_test;
