/*
   Licensed to the Apache Software Foundation (ASF) under one or more
   contributor license agreements.  See the NOTICE file distributed with
   this work for additional information regarding copyright ownership.
   The ASF licenses this file to You under the Apache License, Version 2.0
   (the "License"); you may not use this file except in compliance with
   the License.  You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/
var showControllersOnly = false;
var seriesFilter = "";
var filtersOnlySampleSeries = true;

/*
 * Add header in statistics table to group metrics by category
 * format
 *
 */
function summaryTableHeader(header) {
    var newRow = header.insertRow(-1);
    newRow.className = "tablesorter-no-sort";
    var cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 1;
    cell.innerHTML = "Requests";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 3;
    cell.innerHTML = "Executions";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 7;
    cell.innerHTML = "Response Times (ms)";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 1;
    cell.innerHTML = "Throughput";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 2;
    cell.innerHTML = "Network (KB/sec)";
    newRow.appendChild(cell);
}

/*
 * Populates the table identified by id parameter with the specified data and
 * format
 *
 */
function createTable(table, info, formatter, defaultSorts, seriesIndex, headerCreator) {
    var tableRef = table[0];

    // Create header and populate it with data.titles array
    var header = tableRef.createTHead();

    // Call callback is available
    if(headerCreator) {
        headerCreator(header);
    }

    var newRow = header.insertRow(-1);
    for (var index = 0; index < info.titles.length; index++) {
        var cell = document.createElement('th');
        cell.innerHTML = info.titles[index];
        newRow.appendChild(cell);
    }

    var tBody;

    // Create overall body if defined
    if(info.overall){
        tBody = document.createElement('tbody');
        tBody.className = "tablesorter-no-sort";
        tableRef.appendChild(tBody);
        var newRow = tBody.insertRow(-1);
        var data = info.overall.data;
        for(var index=0;index < data.length; index++){
            var cell = newRow.insertCell(-1);
            cell.innerHTML = formatter ? formatter(index, data[index]): data[index];
        }
    }

    // Create regular body
    tBody = document.createElement('tbody');
    tableRef.appendChild(tBody);

    var regexp;
    if(seriesFilter) {
        regexp = new RegExp(seriesFilter, 'i');
    }
    // Populate body with data.items array
    for(var index=0; index < info.items.length; index++){
        var item = info.items[index];
        if((!regexp || filtersOnlySampleSeries && !info.supportsControllersDiscrimination || regexp.test(item.data[seriesIndex]))
                &&
                (!showControllersOnly || !info.supportsControllersDiscrimination || item.isController)){
            if(item.data.length > 0) {
                var newRow = tBody.insertRow(-1);
                for(var col=0; col < item.data.length; col++){
                    var cell = newRow.insertCell(-1);
                    cell.innerHTML = formatter ? formatter(col, item.data[col]) : item.data[col];
                }
            }
        }
    }

    // Add support of columns sort
    table.tablesorter({sortList : defaultSorts});
}

$(document).ready(function() {

    // Customize table sorter default options
    $.extend( $.tablesorter.defaults, {
        theme: 'blue',
        cssInfoBlock: "tablesorter-no-sort",
        widthFixed: true,
        widgets: ['zebra']
    });

    var data = {"OkPercent": 100.0, "KoPercent": 0.0};
    var dataset = [
        {
            "label" : "FAIL",
            "data" : data.KoPercent,
            "color" : "#FF6347"
        },
        {
            "label" : "PASS",
            "data" : data.OkPercent,
            "color" : "#9ACD32"
        }];
    $.plot($("#flot-requests-summary"), dataset, {
        series : {
            pie : {
                show : true,
                radius : 1,
                label : {
                    show : true,
                    radius : 3 / 4,
                    formatter : function(label, series) {
                        return '<div style="font-size:8pt;text-align:center;padding:2px;color:white;">'
                            + label
                            + '<br/>'
                            + Math.round10(series.percent, -2)
                            + '%</div>';
                    },
                    background : {
                        opacity : 0.5,
                        color : '#000'
                    }
                }
            }
        },
        legend : {
            show : true
        }
    });

    // Creates APDEX table
    createTable($("#apdexTable"), {"supportsControllersDiscrimination": true, "overall": {"data": [0.9974619289340102, 500, 1500, "Total"], "isController": false}, "titles": ["Apdex", "T (Toleration threshold)", "F (Frustration threshold)", "Label"], "items": [{"data": [1.0, 500, 1500, "0.2 setup: gateway healthz"], "isController": false}, {"data": [1.0, 500, 1500, "3.0 queue join (buyer)"], "isController": false}, {"data": [1.0, 500, 1500, "4.1 AI ask (quota_exceeded 200 - expected per-user limit)"], "isController": false}, {"data": [1.0, 500, 1500, "3.1 hold"], "isController": false}, {"data": [1.0, 500, 1500, "3.4 payment create"], "isController": false}, {"data": [1.0, 500, 1500, "4.2 AI result poll"], "isController": false}, {"data": [1.0, 500, 1500, "5.1 invariants: holds_ok <= quota, idem_mismatch == 0, ai_429 == 0"], "isController": false}, {"data": [1.0, 500, 1500, "2.1 queue join (waiter)"], "isController": false}, {"data": [0.0, 500, 1500, "0.1 setup: guard target + JWT fixture self-test"], "isController": false}, {"data": [1.0, 500, 1500, "3.0 queue status (buyer)"], "isController": false}, {"data": [1.0, 500, 1500, "3.2 hold replay (same Idempotency-Key)"], "isController": false}, {"data": [1.0, 500, 1500, "3.6 sandbox webhook"], "isController": false}, {"data": [1.0, 500, 1500, "3.7 order (await ISSUED)"], "isController": false}, {"data": [1.0, 500, 1500, "3.8 checkout verdict: ISSUED"], "isController": false}, {"data": [1.0, 500, 1500, "3.3 order (amount)"], "isController": false}, {"data": [1.0, 500, 1500, "3.5 payment replay (same Idempotency-Key)"], "isController": false}, {"data": [1.0, 500, 1500, "2.2 queue status (poll)"], "isController": false}, {"data": [1.0, 500, 1500, "4.1 AI ask"], "isController": false}, {"data": [1.0, 500, 1500, "1.1 queue join (spike)"], "isController": false}, {"data": [1.0, 500, 1500, "0.3 setup: availability (ticket type)"], "isController": false}]}, function(index, item){
        switch(index){
            case 0:
                item = item.toFixed(3);
                break;
            case 1:
            case 2:
                item = formatDuration(item);
                break;
        }
        return item;
    }, [[0, 0]], 3);

    // Create statistics table
    createTable($("#statisticsTable"), {"supportsControllersDiscrimination": true, "overall": {"data": ["Total", 394, 0, 0.0, 12.601522842639586, 1, 1962, 5.0, 15.0, 19.25, 50.05000000000001, 5.647854818594917, 2.390150052500681, 5.348982821705538], "isController": false}, "titles": ["Label", "#Samples", "FAIL", "Error %", "Average", "Min", "Max", "Median", "90th pct", "95th pct", "99th pct", "Transactions/s", "Received", "Sent"], "items": [{"data": ["0.2 setup: gateway healthz", 1, 0, 0.0, 51.0, 51, 51, 51.0, 51.0, 51.0, 51.0, 19.607843137254903, 3.2552083333333335, 4.863664215686275], "isController": false}, {"data": ["3.0 queue join (buyer)", 5, 0, 0.0, 18.0, 9, 49, 10.0, 49.0, 49.0, 49.0, 1.386193512614361, 0.8934450374272248, 1.3623683116163015], "isController": false}, {"data": ["4.1 AI ask (quota_exceeded 200 - expected per-user limit)", 10, 0, 0.0, 4.6000000000000005, 4, 6, 4.5, 5.9, 6.0, 6.0, 1.9677292404565132, 4.953912091696183, 1.5689950437819757], "isController": false}, {"data": ["3.1 hold", 5, 0, 0.0, 29.8, 19, 47, 30.0, 47.0, 47.0, 47.0, 1.7295053614666207, 0.6715345036319612, 2.1007409849533034], "isController": false}, {"data": ["3.4 payment create", 5, 0, 0.0, 19.6, 15, 27, 16.0, 27.0, 27.0, 27.0, 1.820830298616169, 1.1984761926438456, 1.9086711352876913], "isController": false}, {"data": ["4.2 AI result poll", 50, 0, 0.0, 5.239999999999999, 4, 7, 5.0, 7.0, 7.0, 7.0, 2.4214247663325104, 1.0166200542399146, 1.7328320984067025], "isController": false}, {"data": ["5.1 invariants: holds_ok <= quota, idem_mismatch == 0, ai_429 == 0", 1, 0, 0.0, 31.0, 31, 31, 31.0, 31.0, 31.0, 31.0, 32.25806451612903, 1.8586189516129032, 0.0], "isController": false}, {"data": ["2.1 queue join (waiter)", 10, 0, 0.0, 14.000000000000002, 7, 49, 9.0, 46.10000000000001, 49.0, 49.0, 2.443195699975568, 1.5747159784998779, 2.4326975934522355], "isController": false}, {"data": ["0.1 setup: guard target + JWT fixture self-test", 1, 0, 0.0, 1962.0, 1962, 1962, 1962.0, 1962.0, 1962.0, 1962.0, 0.5096839959225281, 0.0, 0.0], "isController": false}, {"data": ["3.0 queue status (buyer)", 5, 0, 0.0, 4.2, 4, 5, 4.0, 5.0, 5.0, 5.0, 1.6772895001677288, 0.6961406616907079, 1.7965343005702785], "isController": false}, {"data": ["3.2 hold replay (same Idempotency-Key)", 5, 0, 0.0, 8.2, 6, 12, 7.0, 12.0, 12.0, 12.0, 1.7755681818181817, 0.736236572265625, 2.1566911177201704], "isController": false}, {"data": ["3.6 sandbox webhook", 5, 0, 0.0, 15.6, 11, 23, 12.0, 23.0, 23.0, 23.0, 1.8615040953090098, 0.781686290022338, 0.8853051703276248], "isController": false}, {"data": ["3.7 order (await ISSUED)", 5, 0, 0.0, 9.4, 7, 12, 9.0, 12.0, 12.0, 12.0, 1.921598770176787, 1.9921574750192161, 1.3526253843197542], "isController": false}, {"data": ["3.8 checkout verdict: ISSUED", 5, 0, 0.0, 6.4, 1, 15, 1.0, 15.0, 15.0, 15.0, 1.9290123456790123, 0.0018838011188271604, 0.0], "isController": false}, {"data": ["3.3 order (amount)", 5, 0, 0.0, 8.2, 6, 13, 6.0, 13.0, 13.0, 13.0, 1.8005041411595246, 1.561023023946705, 1.2673861181130717], "isController": false}, {"data": ["3.5 payment replay (same Idempotency-Key)", 5, 0, 0.0, 7.8, 6, 10, 8.0, 10.0, 10.0, 10.0, 1.8484288354898337, 1.2653795055452866, 1.9376010859519408], "isController": false}, {"data": ["2.2 queue status (poll)", 200, 0, 0.0, 3.964999999999999, 3, 10, 4.0, 5.0, 6.0, 7.990000000000009, 3.1672631678966208, 0.7650610786906534, 3.433573088556678], "isController": false}, {"data": ["4.1 AI ask", 50, 0, 0.0, 14.399999999999995, 10, 53, 13.0, 16.9, 18.449999999999996, 53.0, 2.405233788724264, 1.1793631692563018, 1.921744215412738], "isController": false}, {"data": ["1.1 queue join (spike)", 20, 0, 0.0, 15.550000000000002, 8, 50, 10.0, 46.400000000000055, 49.95, 50.0, 4.628558204119417, 2.983250404998843, 4.584713463318677], "isController": false}, {"data": ["0.3 setup: availability (ticket type)", 1, 0, 0.0, 13.0, 13, 13, 13.0, 13.0, 13.0, 13.0, 76.92307692307693, 41.16586538461539, 22.986778846153847], "isController": false}]}, function(index, item){
        switch(index){
            // Errors pct
            case 3:
                item = item.toFixed(2) + '%';
                break;
            // Mean
            case 4:
            // Mean
            case 7:
            // Median
            case 8:
            // Percentile 1
            case 9:
            // Percentile 2
            case 10:
            // Percentile 3
            case 11:
            // Throughput
            case 12:
            // Kbytes/s
            case 13:
            // Sent Kbytes/s
                item = item.toFixed(2);
                break;
        }
        return item;
    }, [[0, 0]], 0, summaryTableHeader);

    // Create error table
    createTable($("#errorsTable"), {"supportsControllersDiscrimination": false, "titles": ["Type of error", "Number of errors", "% in errors", "% in all samples"], "items": []}, function(index, item){
        switch(index){
            case 2:
            case 3:
                item = item.toFixed(2) + '%';
                break;
        }
        return item;
    }, [[1, 1]]);

        // Create top5 errors by sampler
    createTable($("#top5ErrorsBySamplerTable"), {"supportsControllersDiscrimination": false, "overall": {"data": ["Total", 394, 0, "", "", "", "", "", "", "", "", "", ""], "isController": false}, "titles": ["Sample", "#Samples", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors"], "items": [{"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}]}, function(index, item){
        return item;
    }, [[0, 0]], 0);

});
