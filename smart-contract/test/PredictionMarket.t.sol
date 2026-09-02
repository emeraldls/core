//SPDX-License-Identifier: MIT
pragma solidity ^0.8.35;

import {Test} from "forge-std/Test.sol";
import {PredictionMarket} from "../src/PredictionMarket.sol";
import {MockUSDC} from "./mocks/MockUSD.sol";

contract PredictonMarketTest is Test {
    PredictionMarket market;
    MockUSDC usdc;

    address user = address(0xBEEF);

    function setUp() public {
        usdc = new MockUSDC();
        market = new PredictionMarket(address(usdc));
        usdc.mint(user, 10e6);
    }

    function testMintCompleteSet() public {
        uint64 expiry = uint64(block.timestamp + 1 days);
        uint256 marketId = market.createMarket(expiry);

        vm.startPrank(user);

        usdc.approve(address(market), 10e6);
        market.mintCompleteSet(marketId, 10e6);

        vm.stopPrank();

        assertEq(usdc.balanceOf(address(market)), 10e6);
        assertEq(usdc.balanceOf(user), 0);

        assertEq(market.balanceOf(user, market.yesTokenId(marketId)), 10e6);
        assertEq(market.balanceOf(user, market.noTokenId(marketId)), 10e6);
    }

    function testBurnCompleteSet() public {
        uint64 expiry = uint64(block.timestamp + 5 days);
        uint256 marketId = market.createMarket(expiry);

        vm.startPrank(user);

        usdc.approve(address(market), 10e6);
        market.mintCompleteSet(marketId, 10e6);

        assertEq(usdc.balanceOf(address(market)), 10e6);
        assertEq(usdc.balanceOf(user), 0);

        market.burnCompleteSet(marketId, 4e6);

        assertEq(usdc.balanceOf(address(market)), 6e6);
        assertEq(usdc.balanceOf(user), 4e6);

        assertEq(market.balanceOf(user, market.yesTokenId(marketId)), 6e6);
        assertEq(market.balanceOf(user, market.noTokenId(marketId)), 6e6);

        vm.stopPrank();
    }

    function testRedemptionWinningOutcome() public {
        uint64 expiry = uint64(block.timestamp + 5 days);
        uint256 marketId = market.createMarket(expiry);

        vm.startPrank(user);

        usdc.approve(address(market), 10e6);
        market.mintCompleteSet(marketId, 10e6);

        vm.warp(expiry);
        vm.stopPrank();
        market.resolveMarket(marketId, PredictionMarket.Outcome.YES);

        (uint256 totalVolume, address creator, uint64 expiryTime, PredictionMarket.Outcome outcome, bool resolved) =
            market.markets(marketId);

        assertEq(uint256(outcome), uint256(PredictionMarket.Outcome.YES));
        assertEq(resolved, true);

        assertEq(market.balanceOf(user, market.yesTokenId(marketId)), 10e6);
        assertEq(market.balanceOf(user, market.noTokenId(marketId)), 10e6);

        vm.prank(user);
        market.redeem(marketId, 6e6);
        assertEq(usdc.balanceOf(user), 6e6);
        assertEq(market.balanceOf(user, market.yesTokenId(marketId)), 4e6);
        assertEq(market.balanceOf(user, market.noTokenId(marketId)), 10e6);

        assertEq(usdc.balanceOf(address(market)), 4e6);
    }

    function testCannotMintAfterExpire() public {
        uint64 expiry = uint64(block.timestamp + 5 days);
        uint256 marketId = market.createMarket(expiry);

        vm.startPrank(user);

        usdc.approve(address(market), 10e6);
        market.mintCompleteSet(marketId, 10e6);

        vm.warp(expiry);

        vm.expectRevert("cannot mint expired market");
        market.mintCompleteSet(marketId, 5e6);

        vm.stopPrank();
    }

    function testNoneOperatorCannotResolveMarkt() public {
        uint64 expiry = uint64(block.timestamp + 5 days);
        uint256 marketId = market.createMarket(expiry);

        vm.warp(expiry);

        address user2 = address(0xFFd1);
        vm.prank(user2);

        vm.expectRevert("operator only access");
        market.resolveMarket(marketId, PredictionMarket.Outcome.YES);
    }
}
