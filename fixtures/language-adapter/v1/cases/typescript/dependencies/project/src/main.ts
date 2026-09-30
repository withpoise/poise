import { addItem } from "./cart";
import { format } from "./lib/format.js";
import * as lib from "./lib";
import type { Item } from "@app/cart";
import { Button } from "@shop/ui";
import { Icon } from "@shop/ui/src/button";
import React from "react";
import data from "./data.json";
import {
  type Item as Line,
  total,
} from "./cart";
export { total as sum } from "./cart";
export type { Item as CartItem } from "./cart";
const lazy = () => import("./lib/format");
const legacy = require("./missing");
const computed = require(name);
